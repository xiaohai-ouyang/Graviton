package envmgr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"

	"github.com/google/uuid"
)

const (
	aiCredTarget       = "Graviton/AI/OpenAICompat"
	legacyAICredTarget = "CodeTool/AI/OpenAICompat"
)

// AIConfig holds settings for the optional OpenAI-compatible lightweight assistant.
type AIConfig struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
}

// LoadAIConfig reads AI settings from settings.toml and the API key from Windows Credential Manager.
func LoadAIConfig(sm *storage.StorageManager) AIConfig {
	cfg := AIConfig{
		BaseURL: "https://api.openai.com/v1",
		Model:   "gpt-4o-mini",
	}
	if sm != nil {
		if sf, _, err := sm.LoadSettings(); err == nil {
			cfg.Enabled = sf.AIEnabled
			if strings.TrimSpace(sf.AIBaseURL) != "" {
				cfg.BaseURL = strings.TrimSpace(sf.AIBaseURL)
			}
			if strings.TrimSpace(sf.AIModel) != "" {
				cfg.Model = strings.TrimSpace(sf.AIModel)
			}
		}
	}
	if raw, err := cred.ReadRaw(aiCredTarget); err == nil {
		cfg.APIKey = string(raw)
	} else if legacyRaw, legacyErr := cred.ReadRaw(legacyAICredTarget); legacyErr == nil {
		cfg.APIKey = string(legacyRaw)
		_ = cred.WriteRaw(aiCredTarget, "openai-compat", legacyRaw)
	}
	return cfg
}

// SaveAIConfig persists AI settings to settings.toml and API key to Windows Credential Manager.
func SaveAIConfig(sm *storage.StorageManager, cfg AIConfig) error {
	if sm == nil {
		return errors.New("storage manager not initialized")
	}
	sf, _, err := sm.LoadSettings()
	if err != nil {
		return err
	}
	sf.AIEnabled = cfg.Enabled
	sf.AIBaseURL = strings.TrimSpace(cfg.BaseURL)
	sf.AIModel = strings.TrimSpace(cfg.Model)
	if err := sm.SaveSettings(sf); err != nil {
		return err
	}

	key := strings.TrimSpace(cfg.APIKey)
	if key == "" {
		_ = cred.DeleteCredential(aiCredTarget)
		_ = cred.DeleteCredential(legacyAICredTarget)
		return nil
	}
	return cred.WriteRaw(aiCredTarget, "openai-compat", []byte(key))
}

func (c AIConfig) IsReady() bool {
	return c.Enabled && strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.Model) != ""
}

func resolveChatCompletionsURL(baseURL string) string {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(u, "/chat/completions") {
		return u
	}
	return u + "/chat/completions"
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// TestAIConfig sends a minimal request to verify the OpenAI-compatible endpoint works.
func TestAIConfig(ctx context.Context, cfg AIConfig) error {
	if strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.Model) == "" {
		return errors.New("请先填写 Base URL 和模型名称")
	}
	_, err := callChatCompletion(ctx, cfg, []chatMessage{
		{Role: "user", Content: "Reply with OK"},
	}, 16, 15*time.Second)
	return err
}

type aiSuggestedCommand struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Command       string `json:"command"`
	Cwd           string `json:"cwd"`
	Shell         string `json:"shell,omitempty"`
	Category      string `json:"category"`
	Pinned        bool   `json:"pinned"`
	ExpectedPort  int    `json:"expectedPort,omitempty"`
	ExpectedPorts []int  `json:"expectedPorts,omitempty"`
}

func (s aiSuggestedCommand) resolveExpectedPorts() []int {
	seen := make(map[int]bool)
	out := make([]int, 0, len(s.ExpectedPorts)+1)
	add := func(p int) {
		if isValidPort(p) && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range s.ExpectedPorts {
		add(p)
	}
	add(s.ExpectedPort)
	return out
}

type aiAnalyzePayload struct {
	Commands []aiSuggestedCommand `json:"commands"`
}

func buildAISystemPrompt(targetShell string) string {
	var syntaxGuide string
	switch targetShell {
	case ShellGitBash:
		syntaxGuide = `当前用户全局默认 Shell 为 gitbash（Git Bash，非登录模式）。
请优先将所有指令（包括已有候选指令与 README 示例）翻译/适配为 Git Bash 语法，例如：
- 环境变量赋值用 export KEY="val"（将 PowerShell 的 $env:KEY="val" 或 CMD 的 set "KEY=val" 转换为 export）
- 路径分隔符优先用正斜杠 /（如 ./.venv/Scripts/python.exe）
- 多命令连接可用 &&`
	case ShellCMD:
		syntaxGuide = `当前用户全局默认 Shell 为 cmd（Windows 命令提示符 cmd.exe）。
请优先将所有指令（包括已有候选指令与 README 示例）翻译/适配为 CMD 语法，例如：
- 环境变量赋值用 set "KEY=val"（将 PowerShell 的 $env:KEY="val" 或 Bash 的 export KEY="val" 转换为 set "KEY=val"）
- Windows 相对路径用反斜杠（如 .\.venv\Scripts\python.exe）`
	default:
		syntaxGuide = `当前用户全局默认 Shell 为 powershell（优先 pwsh 7，回退到 Windows PowerShell 5.1）。
请优先将所有指令（包括已有候选指令与 README 示例）翻译/适配为 PowerShell 语法，例如：
- 环境变量赋值用 $env:KEY = "val"（将 Bash 的 export KEY="val" 或 CMD 的 set "KEY=val" 转换为 $env:KEY = "val"）
- Windows PowerShell 5.1 不支持 && 连接符：需要顺序执行多步命令时，请使用换行（\n）分隔的多行脚本而不是 &&
- Windows 相对路径可用 .\.venv\Scripts\python.exe`
	}

	return fmt.Sprintf(`你是 Windows 平台开发项目启动指令分析与 Shell 语法转换助手。根据提供的项目配置文件、README 摘要与本地扫描出的候选指令，整理并适配出精简、无重复、可直接执行的项目指令列表。
%s

要求：
1. 只返回合法 JSON 对象，格式为：{"commands":[{"id":"已有候选指令ID(如为新发现则省略)","name":"中文名称","command":"可执行命令","cwd":"相对目录(根目录为空字符串)","shell":"留空表示跟随全局默认，仅在必须使用其他Shell时填 powershell|gitbash|cmd","category":"dev|build|test|lint|other","pinned":true,"expectedPorts":[5000]}]}
2. name 使用简短清晰的中文（例如："启动全部开发"、"启动 Web 前端"、"启动 Python 后端"、"构建前端"）。
3. 【严格语义去重】：严禁输出功能等价的重复条目！如果本地候选指令与 README 中的示例启动的是同一个服务或脚本（例如：不同写法启动同一个 app.py / 同一个 npm 脚本），必须合并为一条，直接丢弃多余旧条目（系统以你返回的最终列表为准，只会自动保留标记为 manual 的用户手动指令，不要重复生成与 manual 等价的条目）。
4. 【Python 虚拟环境规范】：当项目存在 .venv / venv / env 时，统一优先直接调用虚拟环境解释器（例如 PowerShell/CMD 用 .\.venv\Scripts\python.exe app.py 或 -m 模块，Git Bash 用 ./.venv/Scripts/python.exe ...），或使用项目已有的 uv run / poetry run；禁止再生成「先执行 Activate.ps1 / activate.bat / source activate 再运行 python」的指令，如已有此类候选请直接合并改写为直接调用虚拟环境解释器。
5. 【过滤一次性初始化命令】：不要提取一次性环境搭建命令（例如创建虚拟环境 python -m venv / conda create、git clone、复制 .env.example、初始化目录等）。依赖安装/同步命令（如 npm/pnpm/yarn install、pip install -r requirements.txt、uv sync）可保留精简条目，但一律设为 pinned: false（折叠到「更多指令」）。
6. 【置顶策略 pinned】：
   - 若项目同时存在一键全启指令（如「启动全部开发」）与多个独立核心子服务启动指令（如前端、Node 后端、Python 后端），请将「一键全启 + 各个核心子服务启动」一并设为 pinned: true（控制在 2~6 条内），其余构建/打包、依赖安装、预览、测试、类型/代码检查设为 pinned: false。
   - 若为单服务项目，将最常用的 2~4 条开发启动与核心构建指令设为 pinned: true，其余辅助脚本设为 pinned: false。
7. 【多预期端口 expectedPorts】：
   - 若某条指令属于长期运行的 Web/API 开发服务（category 为 dev），且可从配置文件、启动脚本或 README 中判断其默认监听端口，请在 expectedPorts 中填入 1~65535 的整数数组（单服务填 [5000]；同时拉起多个子服务的聚合指令如「启动全部开发」填入全部涉及端口，例如 [5173, 3000, 5000]）。
   - 非服务类（build/test/lint/依赖安装）或无法确定端口时填 []。
8. 尽量保留并更新被采用候选指令的 id（优化中文名称或将其语法翻译为当前默认 Shell %q）；与当前默认 Shell 语法一致时，shell 请留空 ""；仅当某条指令天然依赖特定 Shell（如 .sh 需 gitbash、.ps1 需 powershell、.bat/.cmd 需 cmd）且不宜改写时，才在 shell 中显式标注。
9. 不要编造项目里不存在的脚本命令；如果 README 中有重要启动命令而本地扫描遗漏且与现有指令不重复，可以补充。
10. 不要输出任何 Markdown 代码块以外的解释文字。`, syntaxGuide, targetShell)
}

// AnalyzeProjectWithAI calls the configured lightweight model to refine Chinese labels,
// translate commands for the user's global defaultShell, deduplicate equivalents, select core pinned commands,
// and discover any missing launch commands from README/configs.
func AnalyzeProjectWithAI(ctx context.Context, cfg AIConfig, proj storage.ProjectRecord, defaultShell string) ([]storage.ProjectCommand, error) {
	if !cfg.IsReady() {
		return nil, errors.New("AI 辅助未启用或配置不完整")
	}

	targetShell := NormalizeDefaultShell(defaultShell)
	contextText := buildProjectContextForAI(proj, targetShell)
	systemPrompt := buildAISystemPrompt(targetShell)

	raw, err := callChatCompletion(ctx, cfg, []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: contextText},
	}, 2048, 45*time.Second)
	if err != nil {
		return nil, err
	}

	cleaned := extractJSONBlock(raw)
	var parsed aiAnalyzePayload
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("AI 返回格式解析失败: %w", err)
	}
	if len(parsed.Commands) == 0 {
		return nil, errors.New("AI 未返回有效指令")
	}

	merged := mergeAICommands(proj.Commands, parsed.Commands, targetShell)
	if len(merged) == 0 {
		return nil, errors.New("AI 未返回有效指令")
	}
	return merged, nil
}

func commandMergeKey(cwd, command string) string {
	return normalizeRelCwd(cwd) + "::" + NormalizeCommandText(command)
}

var (
	reVenvActivateScript = regexp.MustCompile(`(?i)^(?:(?:\.|source|&|call)\s+)?["']?(?:[^"'\s]*[\\/])?(?:scripts|bin)[\\/]activate(?:\.ps1|\.bat|\.cmd|\.sh|\.csh|\.fish)?["']?$`)
	reCondaActivate      = regexp.MustCompile(`(?i)^(?:call\s+)?conda\s+activate\b`)
	reDirectVenvExe      = regexp.MustCompile(`(?i)^(?:[^"'\s]*[\\/])?(?:\.?venv|env|virtualenv)[\\/](?:scripts|bin)[\\/]([^\\/\s"']+)$`)
	reChangeDirStmt      = regexp.MustCompile(`(?i)^(?:cd(?:\s+/d)?|set-location|sl|pushd)\s+(.+)$`)
)

var pythonModuleCLIs = map[string]bool{
	"uvicorn":   true,
	"flask":     true,
	"pytest":    true,
	"pip":       true,
	"pip3":      true,
	"streamlit": true,
	"fastapi":   true,
	"gunicorn":  true,
	"celery":    true,
}

type commandSemantics struct {
	signature  string
	preference int // higher is preferred when deduplicating semantic equivalents
}

func normalizeRelCwd(cwd string) string {
	s := strings.TrimSpace(cwd)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = path.Clean(s)
	if s == "." || s == "/" {
		return ""
	}
	s = strings.TrimPrefix(s, "./")
	return strings.ToLower(s)
}

func joinNormalizedCwd(base, rel string) string {
	rel = strings.Trim(strings.TrimSpace(rel), `"'`)
	if rel == "" {
		return base
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	if base == "" {
		return normalizeRelCwd(rel)
	}
	return normalizeRelCwd(base + "/" + rel)
}

// splitCommandStatements splits a shell script into sequential statements on \n, &&, and ; outside quotes.
func splitCommandStatements(raw string) []string {
	normalized := NormalizeCommandText(raw)
	if normalized == "" {
		return nil
	}
	var stmts []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(normalized); i++ {
		ch := normalized[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			cur.WriteByte(ch)
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			cur.WriteByte(ch)
			continue
		}
		if ch == '\n' || ch == ';' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			continue
		}
		if ch == '&' && i+1 < len(normalized) && normalized[i+1] == '&' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			i++
			continue
		}
		cur.WriteByte(ch)
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}

func tokenizeStatement(stmt string) []string {
	var tokens []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(stmt); i++ {
		ch := stmt[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == ' ' || ch == '\t' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func stripStatementLauncherPrefix(stmt string) string {
	s := strings.TrimSpace(stmt)
	if strings.HasPrefix(s, "& ") || strings.HasPrefix(s, "&\t") {
		s = strings.TrimSpace(s[1:])
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "call ") || strings.HasPrefix(lower, "call\t") {
		s = strings.TrimSpace(s[4:])
	}
	return s
}

func normalizeArgToken(tok string) string {
	t := strings.TrimSpace(tok)
	if t == "" {
		return ""
	}
	// Normalize simple relative script paths like .\app.py or ./app.py to app.py
	if strings.HasPrefix(t, `.\`) || strings.HasPrefix(t, `./`) {
		t = strings.ReplaceAll(t, "\\", "/")
		t = strings.TrimPrefix(t, "./")
	}
	return t
}

func isPlainPythonExe(tok string) bool {
	lower := strings.ToLower(strings.TrimSpace(tok))
	switch lower {
	case "python", "python3", "python.exe", "python3.exe", "py", "py.exe":
		return true
	}
	return false
}

// analyzeCommandSemantics extracts a canonical semantic signature so equivalent commands
// (e.g. Activate.ps1 + python app.py vs .\.venv\Scripts\python.exe app.py, or leading cd)
// collapse reliably, and scores which variant should win.
func analyzeCommandSemantics(cwd, rawCmd string) commandSemantics {
	effectiveCwd := normalizeRelCwd(cwd)
	stmts := splitCommandStatements(rawCmd)
	if len(stmts) == 0 {
		return commandSemantics{signature: effectiveCwd + "::", preference: 0}
	}

	usedActivation := false
	usedDirectVenv := false
	usedManagedPy := false
	usedInlineCd := false

	normStmts := make([]string, 0, len(stmts))
	for _, rawStmt := range stmts {
		s := strings.TrimSpace(rawStmt)
		if s == "" {
			continue
		}
		if reVenvActivateScript.MatchString(s) || reCondaActivate.MatchString(s) {
			usedActivation = true
			continue
		}
		if m := reChangeDirStmt.FindStringSubmatch(s); len(m) == 2 && len(normStmts) == 0 {
			effectiveCwd = joinNormalizedCwd(effectiveCwd, m[1])
			usedInlineCd = true
			continue
		}

		cleaned := stripStatementLauncherPrefix(s)
		tokens := tokenizeStatement(cleaned)
		if len(tokens) == 0 {
			continue
		}

		exe := tokens[0]
		args := tokens[1:]

		// Collapse uv/poetry/pipenv python wrappers to the underlying python invocation.
		if len(tokens) >= 3 && strings.EqualFold(tokens[1], "run") {
			lower0 := strings.ToLower(tokens[0])
			if lower0 == "uv" || lower0 == "poetry" || lower0 == "pipenv" {
				if isPlainPythonExe(tokens[2]) || pythonModuleCLIs[strings.ToLower(tokens[2])] {
					usedManagedPy = true
					exe = tokens[2]
					args = tokens[3:]
				}
			}
		}

		normExe := strings.ToLower(strings.ReplaceAll(exe, "\\", "/"))
		if m := reDirectVenvExe.FindStringSubmatch(exe); len(m) == 2 {
			usedDirectVenv = true
			bin := strings.ToLower(strings.TrimSuffix(m[1], ".exe"))
			if bin == "python" || bin == "python3" {
				normExe = "python"
			} else if pythonModuleCLIs[bin] {
				normExe = "pymod:" + strings.TrimSuffix(bin, "3")
			} else {
				normExe = bin
			}
		} else if isPlainPythonExe(exe) {
			normExe = "python"
		} else if bin := strings.TrimSuffix(normExe, ".exe"); pythonModuleCLIs[bin] {
			normExe = "pymod:" + strings.TrimSuffix(bin, "3")
		}

		// Collapse `python -m <tool> ...` to `pymod:<tool> ...` so it matches direct `<tool> ...`.
		if normExe == "python" && len(args) >= 2 && args[0] == "-m" {
			mod := strings.ToLower(args[1])
			if pythonModuleCLIs[mod] {
				normExe = "pymod:" + strings.TrimSuffix(mod, "3")
				args = args[2:]
			}
		}

		parts := make([]string, 0, len(args)+1)
		parts = append(parts, normExe)
		for _, a := range args {
			if na := normalizeArgToken(a); na != "" {
				parts = append(parts, na)
			}
		}
		normStmts = append(normStmts, strings.Join(parts, " "))
	}

	// Score preference: direct venv / uv / poetry > plain > activation script; prefer explicit cwd over inline cd.
	pref := 20
	switch {
	case usedDirectVenv && !usedActivation:
		pref = 40
	case usedManagedPy && !usedActivation:
		pref = 35
	case usedActivation:
		pref = 10
	}
	if !usedInlineCd {
		pref += 2
	}

	if len(normStmts) == 0 {
		// Pure activation or cd command without an actual executable target: fall back to literal key.
		return commandSemantics{
			signature:  commandMergeKey(cwd, rawCmd),
			preference: pref,
		}
	}

	return commandSemantics{
		signature:  effectiveCwd + "::" + strings.Join(normStmts, " && "),
		preference: pref,
	}
}

func mergeAICommands(existing []storage.ProjectCommand, suggested []aiSuggestedCommand, targetShell string) []storage.ProjectCommand {
	targetShell = NormalizeDefaultShell(targetShell)

	existingByID := make(map[string]storage.ProjectCommand, len(existing))
	existingByKey := make(map[string]storage.ProjectCommand, len(existing))
	existingBySem := make(map[string]storage.ProjectCommand, len(existing))
	for _, c := range existing {
		if c.Source == "manual" {
			continue
		}
		if c.ID != "" {
			existingByID[c.ID] = c
		}
		existingByKey[commandMergeKey(c.Cwd, c.Command)] = c
		sem := analyzeCommandSemantics(c.Cwd, c.Command)
		if _, exists := existingBySem[sem.signature]; !exists {
			existingBySem[sem.signature] = c
		}
	}

	out := make([]storage.ProjectCommand, 0, len(suggested)+4)
	manualIDs := make(map[string]bool)
	manualKeys := make(map[string]bool)
	manualSems := make(map[string]bool)
	consumedIDs := make(map[string]bool)
	outIdxByKey := make(map[string]int)
	outIdxBySem := make(map[string]int)
	outPrefByIdx := make(map[int]int)

	// Keep manual commands untouched at the top.
	for _, c := range existing {
		if c.Source == "manual" {
			c.NormalizeExpectedPorts()
			if c.ID != "" {
				manualIDs[c.ID] = true
				consumedIDs[c.ID] = true
			}
			manualKeys[commandMergeKey(c.Cwd, c.Command)] = true
			manualSems[analyzeCommandSemantics(c.Cwd, c.Command).signature] = true
			out = append(out, c)
		}
	}

	for _, s := range suggested {
		sid := strings.TrimSpace(s.ID)
		if sid != "" && manualIDs[sid] {
			continue
		}
		cmdStr := NormalizeCommandText(s.Command)
		if cmdStr == "" {
			continue
		}
		cwd := strings.TrimSpace(s.Cwd)
		key := commandMergeKey(cwd, cmdStr)
		sem := analyzeCommandSemantics(cwd, cmdStr)
		if manualKeys[key] || manualSems[sem.signature] {
			continue
		}

		shellOverride := NormalizeShellOverride(s.Shell)
		if shellOverride == targetShell {
			shellOverride = ShellDefault
		}

		cat := normalizeCategory(s.Category)
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = cmdStr
		}

		var matched *storage.ProjectCommand
		if sid != "" && !consumedIDs[sid] {
			if prev, ok := existingByID[sid]; ok {
				copyPrev := prev
				matched = &copyPrev
			}
		}
		if matched == nil {
			if prev, ok := existingByKey[key]; ok && (prev.ID == "" || !consumedIDs[prev.ID]) {
				copyPrev := prev
				matched = &copyPrev
			}
		}
		if matched == nil {
			if prev, ok := existingBySem[sem.signature]; ok && (prev.ID == "" || !consumedIDs[prev.ID]) {
				copyPrev := prev
				matched = &copyPrev
			}
		}

		aiPorts := s.resolveExpectedPorts()
		var candidate storage.ProjectCommand
		if matched != nil {
			if matched.ID != "" {
				consumedIDs[matched.ID] = true
			} else {
				matched.ID = uuid.NewString()
			}
			candidate = *matched
			candidate.Name = name
			candidate.Command = cmdStr
			candidate.Cwd = cwd
			candidate.SubProject = cwd
			candidate.Shell = shellOverride
			candidate.Category = cat
			candidate.Pinned = s.Pinned
			candidate.Source = "ai"
			if len(aiPorts) > 0 {
				candidate.ExpectedPorts = aiPorts
				candidate.ExpectedPort = aiPorts[0]
			} else if cat != "dev" {
				candidate.ExpectedPort = 0
				candidate.ExpectedPorts = nil
			}
		} else {
			candidate = storage.ProjectCommand{
				ID:            uuid.NewString(),
				Name:          name,
				Command:       cmdStr,
				Cwd:           cwd,
				Shell:         shellOverride,
				Category:      cat,
				Pinned:        s.Pinned,
				Source:        "ai",
				SubProject:    cwd,
				ExpectedPorts: aiPorts,
			}
		}
		candidate.NormalizeExpectedPorts()

		// Deduplicate against already-emitted AI commands (literal or semantic equivalence).
		dupIdx, hasDup := outIdxByKey[key]
		if !hasDup {
			dupIdx, hasDup = outIdxBySem[sem.signature]
		}
		if hasDup {
			prevCmd := out[dupIdx]
			prevPref := outPrefByIdx[dupIdx]
			if sem.preference > prevPref {
				// Replace lower-preference duplicate (e.g. Activate.ps1 + python) with preferred direct venv invocation,
				// preserving any existing command ID already bound to prevCmd so running state & logs stay attached.
				if matched == nil && prevCmd.ID != "" {
					if _, wasExisting := existingByID[prevCmd.ID]; wasExisting {
						candidate.ID = prevCmd.ID
					}
				}
				if !candidate.Pinned && prevCmd.Pinned {
					candidate.Pinned = true
				}
				if len(candidate.EffectiveExpectedPorts()) == 0 && len(prevCmd.EffectiveExpectedPorts()) > 0 {
					candidate.ExpectedPort = prevCmd.ExpectedPort
					candidate.ExpectedPorts = prevCmd.ExpectedPorts
					candidate.NormalizeExpectedPorts()
				}
				out[dupIdx] = candidate
				outIdxByKey[key] = dupIdx
				outIdxBySem[sem.signature] = dupIdx
				outPrefByIdx[dupIdx] = sem.preference
			} else {
				// Keep existing preferred entry, merging pinned / port metadata if missing.
				if !prevCmd.Pinned && candidate.Pinned {
					out[dupIdx].Pinned = true
				}
				if len(prevCmd.EffectiveExpectedPorts()) == 0 && len(candidate.EffectiveExpectedPorts()) > 0 {
					out[dupIdx].ExpectedPort = candidate.ExpectedPort
					out[dupIdx].ExpectedPorts = candidate.ExpectedPorts
					out[dupIdx].NormalizeExpectedPorts()
				}
			}
			continue
		}

		idx := len(out)
		out = append(out, candidate)
		outIdxByKey[key] = idx
		outIdxBySem[sem.signature] = idx
		outPrefByIdx[idx] = sem.preference
	}

	return out
}

func normalizeCategory(cat string) string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "dev", "build", "test", "lint":
		return strings.ToLower(strings.TrimSpace(cat))
	default:
		return "other"
	}
}

func buildProjectContextForAI(proj storage.ProjectRecord, targetShell string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("项目名称: %s\n技术栈: %s\n当前全局默认 Shell: %s\n\n", proj.Name, strings.Join(proj.TechStack, ", "), targetShell))

	appendSnippet := func(title, relPath string, maxBytes int) {
		p := filepath.Join(proj.Path, relPath)
		data, err := os.ReadFile(p)
		if err != nil {
			return
		}
		text := string(data)
		if len(text) > maxBytes {
			text = text[:maxBytes] + "\n...(truncated)"
		}
		sb.WriteString(fmt.Sprintf("--- %s ---\n%s\n\n", title, text))
	}

	appendSnippet("package.json", "package.json", 2500)
	appendSnippet("wails.json", "wails.json", 1000)
	appendSnippet("pyproject.toml", "pyproject.toml", 1500)
	appendSnippet("requirements.txt", "requirements.txt", 1000)
	appendSnippet("pom.xml", "pom.xml", 1500)
	appendSnippet("build.gradle", "build.gradle", 1500)
	appendSnippet("build.gradle.kts", "build.gradle.kts", 1500)
	appendSnippet("vite.config.ts", "vite.config.ts", 1200)
	appendSnippet("vite.config.js", "vite.config.js", 1200)
	appendSnippet("vue.config.js", "vue.config.js", 1200)
	appendFilteredPortSnippet(&sb, proj.Path, "application.yml", filepath.Join("src", "main", "resources", "application.yml"), 1200)
	appendFilteredPortSnippet(&sb, proj.Path, "application.yaml", filepath.Join("src", "main", "resources", "application.yaml"), 1200)
	appendFilteredPortSnippet(&sb, proj.Path, "application.properties", filepath.Join("src", "main", "resources", "application.properties"), 1200)
	appendFilteredPortSnippet(&sb, proj.Path, ".env (port hints)", ".env", 600)
	appendFilteredPortSnippet(&sb, proj.Path, ".env.development (port hints)", ".env.development", 600)
	appendSnippet("README.md", "README.md", 4000)

	if venv := detectPythonVenv(proj.Path, targetShell); venv != "" {
		sb.WriteString(fmt.Sprintf("检测到根目录 Python 虚拟环境: %s\n\n", venv))
	}

	// Include compact configuration and port hints from existing sub-projects (up to 5 subdirs).
	subDirSeen := make(map[string]bool)
	subDirs := make([]string, 0, 5)
	addSubDir := func(rel string) {
		norm := normalizeRelCwd(rel)
		if norm == "" || subDirSeen[norm] || len(subDirs) >= 5 {
			return
		}
		full := filepath.Join(proj.Path, filepath.FromSlash(norm))
		if !dirExists(full) {
			return
		}
		subDirSeen[norm] = true
		subDirs = append(subDirs, norm)
	}
	for _, c := range proj.Commands {
		addSubDir(c.Cwd)
	}
	for _, sub := range commonSubDirs {
		addSubDir(sub)
	}
	for _, sub := range subDirs {
		subFull := filepath.Join(proj.Path, filepath.FromSlash(sub))
		appendSnippet(sub+"/package.json", filepath.Join(filepath.FromSlash(sub), "package.json"), 1500)
		appendSnippet(sub+"/vite.config.ts", filepath.Join(filepath.FromSlash(sub), "vite.config.ts"), 800)
		appendSnippet(sub+"/vite.config.js", filepath.Join(filepath.FromSlash(sub), "vite.config.js"), 800)
		appendSnippet(sub+"/vue.config.js", filepath.Join(filepath.FromSlash(sub), "vue.config.js"), 800)
		appendSnippet(sub+"/pyproject.toml", filepath.Join(filepath.FromSlash(sub), "pyproject.toml"), 800)
		appendSnippet(sub+"/requirements.txt", filepath.Join(filepath.FromSlash(sub), "requirements.txt"), 600)
		appendFilteredPortSnippet(&sb, proj.Path, sub+"/.env (port hints)", filepath.Join(filepath.FromSlash(sub), ".env"), 400)
		appendFilteredPortSnippet(&sb, proj.Path, sub+"/.env.development (port hints)", filepath.Join(filepath.FromSlash(sub), ".env.development"), 400)
		if venv := detectPythonVenv(subFull, targetShell); venv != "" {
			sb.WriteString(fmt.Sprintf("检测到子目录 %s 的 Python 虚拟环境: %s\n\n", sub, venv))
		}
	}

	sb.WriteString("--- 本地已有候选指令 ---\n")
	for _, c := range proj.Commands {
		ports := c.EffectiveExpectedPorts()
		sourceNote := c.Source
		if sourceNote == "manual" {
			sourceNote = "manual(用户手动指令，系统自动保留，请勿重复生成)"
		}
		sb.WriteString(fmt.Sprintf("- id=%q source=%q name=%q command=%q cwd=%q shell=%q category=%q pinned=%v expectedPorts=%v\n",
			c.ID, sourceNote, c.Name, c.Command, c.Cwd, c.Shell, c.Category, c.Pinned, ports))
	}
	return sb.String()
}

// appendFilteredPortSnippet extracts only non-sensitive port/host/profile lines so secrets never leave the machine.
func appendFilteredPortSnippet(sb *strings.Builder, rootPath, title, relPath string, maxBytes int) {
	data, err := os.ReadFile(filepath.Join(rootPath, relPath))
	if err != nil {
		return
	}
	sensitiveKeywords := []string{"secret", "password", "passwd", "token", "api_key", "apikey", "private_key", "credential", "auth", "jwt", "access_key"}
	keepKeywords := []string{"port", "server", "profile", "host", "url", "addr", "listen"}

	var kept []string
	for _, rawLine := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lower := strings.ToLower(trimmed)
		isSensitive := false
		for _, bad := range sensitiveKeywords {
			if strings.Contains(lower, bad) {
				isSensitive = true
				break
			}
		}
		if isSensitive {
			continue
		}
		for _, good := range keepKeywords {
			if strings.Contains(lower, good) {
				kept = append(kept, rawLine)
				break
			}
		}
	}
	if len(kept) == 0 {
		return
	}
	text := strings.Join(kept, "\n")
	if len(text) > maxBytes {
		text = text[:maxBytes] + "\n...(truncated)"
	}
	sb.WriteString(fmt.Sprintf("--- %s ---\n%s\n\n", title, text))
}

func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "```json"); idx != -1 {
		s = s[idx+7:]
		if end := strings.Index(s, "```"); end != -1 {
			s = s[:end]
		}
	} else if idx := strings.Index(s, "```"); idx != -1 {
		s = s[idx+3:]
		if end := strings.Index(s, "```"); end != -1 {
			s = s[:end]
		}
	}
	return strings.TrimSpace(s)
}

func callChatCompletion(ctx context.Context, cfg AIConfig, messages []chatMessage, maxTokens int, timeout time.Duration) (string, error) {
	endpoint := resolveChatCompletionsURL(cfg.BaseURL)
	reqBody := chatRequest{
		Model:       strings.TrimSpace(cfg.Model),
		Messages:    messages,
		Temperature: 0.2,
		MaxTokens:   maxTokens,
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(cfg.APIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.APIKey))
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 AI 接口失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI 接口返回错误 (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("解析 AI 响应失败: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("AI 返回内容为空")
	}
	return parsed.Choices[0].Message.Content, nil
}
