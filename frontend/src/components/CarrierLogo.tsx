import React from 'react';
import broadnetLogo from '../assets/images/logo-broadnet.png';
import telecomLogo from '../assets/images/logo-telecom.png';
import unicomLogo from '../assets/images/logo-unicom.png';
import mobileLogo from '../assets/images/logo-mobile.png';
import { TelecomCarrierId } from '../types';

export type CarrierLogoSize = 'xs' | 'sm' | 'row' | 'md' | 'avatar' | 'lg';

interface CarrierLogoProps {
  carrier: TelecomCarrierId;
  size?: CarrierLogoSize;
  className?: string;
}

const CARRIER_META: Record<
  TelecomCarrierId,
  { src: string; alt: string; fullBleed?: boolean }
> = {
  broadnet: {
    src: broadnetLogo,
    alt: '中国广电',
  },
  telecom: {
    src: telecomLogo,
    alt: '中国电信',
    fullBleed: true,
  },
  unicom: {
    src: unicomLogo,
    alt: '中国联通',
  },
  mobile: {
    src: mobileLogo,
    alt: '中国移动',
  },
};

const PADDED_BOX_CLASSES: Record<Exclude<CarrierLogoSize, 'xs'>, string> = {
  sm: 'h-6 w-6 rounded-lg p-1 shadow-2xs',
  row: 'h-7 w-7 rounded-lg p-1 shadow-2xs',
  md: 'h-8 w-8 rounded-lg p-1 shadow-2xs',
  avatar: 'h-9 w-9 rounded-xl p-1.5 shadow-2xs',
  lg: 'h-14 w-14 rounded-2xl p-2.5 shadow-xs',
};

const FULL_BLEED_BOX_CLASSES: Record<Exclude<CarrierLogoSize, 'xs'>, string> = {
  sm: 'h-6 w-6 overflow-hidden rounded-lg shadow-2xs',
  row: 'h-7 w-7 overflow-hidden rounded-lg shadow-2xs',
  md: 'h-8 w-8 overflow-hidden rounded-lg shadow-2xs',
  avatar: 'h-9 w-9 overflow-hidden rounded-xl shadow-2xs',
  lg: 'h-14 w-14 overflow-hidden rounded-2xl shadow-xs',
};

export const CarrierLogo: React.FC<CarrierLogoProps> = ({
  carrier,
  size = 'md',
  className = '',
}) => {
  const { src, alt, fullBleed } = CARRIER_META[carrier] || CARRIER_META.broadnet;

  if (size === 'xs') {
    return (
      <img
        src={src}
        alt=""
        aria-hidden="true"
        draggable={false}
        className={`h-4 w-4 shrink-0 select-none object-contain ${
          fullBleed ? 'rounded-[4px]' : ''
        } ${className}`}
      />
    );
  }

  if (fullBleed) {
    return (
      <span
        title={alt}
        className={`flex shrink-0 items-center justify-center border border-neutral-200/80 bg-white dark:border-neutral-700/80 ${FULL_BLEED_BOX_CLASSES[size]} ${className}`}
      >
        <img
          src={src}
          alt={alt}
          draggable={false}
          className="h-full w-full select-none object-contain"
        />
      </span>
    );
  }

  return (
    <span
      title={alt}
      className={`flex shrink-0 items-center justify-center border border-neutral-200/80 bg-white dark:border-neutral-700/80 dark:bg-neutral-800/90 ${PADDED_BOX_CLASSES[size]} ${className}`}
    >
      <img
        src={src}
        alt={alt}
        draggable={false}
        className="h-full w-full select-none object-contain"
      />
    </span>
  );
};
