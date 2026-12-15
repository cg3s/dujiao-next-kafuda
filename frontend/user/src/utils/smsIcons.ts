export type SmsBrandId =
  | 'openai'
  | 'google'
  | 'youtube'
  | 'claude'
  | 'telegram'
  | 'whatsapp'
  | 'discord'
  | 'apple'
  | 'microsoft'
  | 'x'
  | 'instagram'
  | 'facebook'
  | 'tiktok'
  | 'amazon'
  | 'paypal'
  | 'netflix'
  | 'spotify'
  | 'steam'
  | 'wechat'
  | 'line'
  | 'linkedin'
  | 'snapchat'
  | 'github'
  | 'uber'
  | 'binance'
  | 'coinbase'
  | 'generic'

export interface SmsServiceIconMeta {
  brand: SmsBrandId
  monogram: string
  bgClass: string
  textClass: string
}

const GENERIC_PALETTES: Array<{ bgClass: string; textClass: string }> = [
  { bgClass: 'bg-blue-500/12 border-blue-500/20', textClass: 'text-blue-600 dark:text-blue-400' },
  { bgClass: 'bg-emerald-500/12 border-emerald-500/20', textClass: 'text-emerald-600 dark:text-emerald-400' },
  { bgClass: 'bg-violet-500/12 border-violet-500/20', textClass: 'text-violet-600 dark:text-violet-400' },
  { bgClass: 'bg-amber-500/12 border-amber-500/20', textClass: 'text-amber-700 dark:text-amber-400' },
  { bgClass: 'bg-rose-500/12 border-rose-500/20', textClass: 'text-rose-600 dark:text-rose-400' },
  { bgClass: 'bg-cyan-500/12 border-cyan-500/20', textClass: 'text-cyan-700 dark:text-cyan-400' },
  { bgClass: 'bg-indigo-500/12 border-indigo-500/20', textClass: 'text-indigo-600 dark:text-indigo-400' },
  { bgClass: 'bg-teal-500/12 border-teal-500/20', textClass: 'text-teal-700 dark:text-teal-400' },
]

function hashString(input: string): number {
  let h = 0
  for (let i = 0; i < input.length; i += 1) {
    h = (h * 31 + input.charCodeAt(i)) >>> 0
  }
  return h
}

function buildMonogram(name: string, code: string): string {
  const cleaned = name.replace(/[()[\]{},/\\|·•\-_]+/g, ' ').trim()
  if (!cleaned) {
    return (code.trim().slice(0, 2) || 'SM').toUpperCase()
  }
  const firstChar = cleaned.charAt(0)
  if (/[\u4e00-\u9fff\u3040-\u30ff\uac00-\ud7af]/.test(firstChar)) {
    return firstChar
  }
  const parts = cleaned.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) {
    return `${parts[0]!.charAt(0)}${parts[1]!.charAt(0)}`.toUpperCase()
  }
  return cleaned.slice(0, 2).toUpperCase()
}

export function resolveSmsServiceIcon(
  serviceName?: string,
  serviceCode?: string,
  featuredKey?: string,
): SmsServiceIconMeta {
  const name = String(serviceName || '').trim()
  const code = String(serviceCode || '').trim().toLowerCase()
  const featured = String(featuredKey || '').trim().toLowerCase()
  const hay = `${name.toLowerCase()} ${code}`

  let brand: SmsBrandId = 'generic'
  if (featured === 'openai' || code === 'dr' || /\bopenai\b|chatgpt|\bcodex\b/.test(hay)) {
    brand = 'openai'
  } else if (featured === 'claude' || code === 'acl' || /\bclaude\b|anthropic/.test(hay)) {
    brand = 'claude'
  } else if (featured === 'google' || code === 'go' || /\bgoogle\b|\bgmail\b/.test(hay)) {
    brand = 'google'
  } else if (/\byoutube\b/.test(hay)) {
    brand = 'youtube'
  } else if (code === 'tg' || /\btelegram\b/.test(hay)) {
    brand = 'telegram'
  } else if (code === 'wa' || /\bwhatsapp\b/.test(hay)) {
    brand = 'whatsapp'
  } else if (code === 'ds' || /\bdiscord\b/.test(hay)) {
    brand = 'discord'
  } else if (code === 'wx' || /\bapple\b|\bicloud\b/.test(hay)) {
    brand = 'apple'
  } else if (code === 'mm' || /\bmicrosoft\b|\boutlook\b|\bhotmail\b|\bazure\b|\bxbox\b/.test(hay)) {
    brand = 'microsoft'
  } else if (code === 'tw' || /\btwitter\b|\bx\.com\b/.test(hay)) {
    brand = 'x'
  } else if (code === 'ig' || /\binstagram\b/.test(hay)) {
    brand = 'instagram'
  } else if (code === 'fb' || /\bfacebook\b|\bmeta\b/.test(hay)) {
    brand = 'facebook'
  } else if (code === 'lf' || /\btiktok\b|\bdouyin\b/.test(hay)) {
    brand = 'tiktok'
  } else if (code === 'am' || /\bamazon\b|\baws\b/.test(hay)) {
    brand = 'amazon'
  } else if (code === 'ts' || /\bpaypal\b/.test(hay)) {
    brand = 'paypal'
  } else if (code === 'nf' || /\bnetflix\b/.test(hay)) {
    brand = 'netflix'
  } else if (/\bspotify\b/.test(hay)) {
    brand = 'spotify'
  } else if (code === 'mt' || /\bsteam\b/.test(hay)) {
    brand = 'steam'
  } else if (code === 'wb' || /\bwechat\b|\bweixin\b|微信/.test(hay)) {
    brand = 'wechat'
  } else if (code === 'me' || /\bline\b/.test(hay)) {
    brand = 'line'
  } else if (code === 'tn' || /\blinkedin\b/.test(hay)) {
    brand = 'linkedin'
  } else if (code === 'fu' || /\bsnapchat\b/.test(hay)) {
    brand = 'snapchat'
  } else if (/\bgithub\b/.test(hay)) {
    brand = 'github'
  } else if (code === 'ub' || /\buber\b/.test(hay)) {
    brand = 'uber'
  } else if (/\bbinance\b/.test(hay)) {
    brand = 'binance'
  } else if (/\bcoinbase\b/.test(hay)) {
    brand = 'coinbase'
  }

  const palette = GENERIC_PALETTES[hashString(name.toLowerCase() || code || 'sms') % GENERIC_PALETTES.length]!
  return {
    brand,
    monogram: buildMonogram(name, code),
    bgClass: palette.bgClass,
    textClass: palette.textClass,
  }
}

export type CountryFlagSpec =
  | { kind: 'h2'; colors: [string, string] }
  | { kind: 'h3'; colors: [string, string, string]; emblem?: 'sun' | 'wheel' | 'star-gold' | 'star-red' | 'band-wide' }
  | { kind: 'v3'; colors: [string, string, string]; emblem?: 'maple' | 'star-gold' | 'dot-brown' }
  | { kind: 'v2-left'; leftRatio: number; colors: [string, string]; emblem?: 'crescent-white' | 'crescent-red' | 'dot-gold' }
  | { kind: 'cross'; bg: string; cross: string; inner?: string; centered?: boolean }
  | { kind: 'disc'; bg: string; disc: string; offsetX?: number }
  | { kind: 'star'; bg: string; star: string }
  | { kind: 'crescent'; bg: string; fg: string; disc?: string }
  | { kind: 'canton-stripes'; stripeA: string; stripeB: string; canton: string; emblem: 'us' | 'my' | 'gr' | 'lr' }
  | { kind: 'hoist-tri'; top: string; bot: string; tri: string; star?: string }
  | { kind: 'arab'; hoist: string; colors: [string, string, string]; triangle?: boolean }
  | { kind: 'special'; id: 'gb' | 'br' | 'kr' | 'cn' | 'hk' | 'tw' | 'il' | 'sa' | 'kz' | 'au' | 'nz' | 'za' | 'cl' | 'np' | 'th' | 'sg' | 'qa' | 'bh' | 'ke' | 'ge' | 'co' }
  | { kind: 'fallback'; label: string }

const COUNTRY_NAME_TO_ISO: Record<string, string> = {
  afghanistan: 'AF',
  albania: 'AL',
  algeria: 'DZ',
  angola: 'AO',
  argentina: 'AR',
  armenia: 'AM',
  australia: 'AU',
  austria: 'AT',
  azerbaijan: 'AZ',
  bahrain: 'BH',
  bangladesh: 'BD',
  belarus: 'BY',
  belgium: 'BE',
  benin: 'BJ',
  bolivia: 'BO',
  bosnia: 'BA',
  'bosnia and herzegovina': 'BA',
  botswana: 'BW',
  brazil: 'BR',
  brunei: 'BN',
  bulgaria: 'BG',
  'burkina faso': 'BF',
  burundi: 'BI',
  cambodia: 'KH',
  cameroon: 'CM',
  canada: 'CA',
  chad: 'TD',
  chile: 'CL',
  china: 'CN',
  colombia: 'CO',
  congo: 'CG',
  'dr congo': 'CD',
  'democratic republic of the congo': 'CD',
  'costa rica': 'CR',
  "cote d'ivoire": 'CI',
  'ivory coast': 'CI',
  croatia: 'HR',
  cuba: 'CU',
  cyprus: 'CY',
  czech: 'CZ',
  czechia: 'CZ',
  'czech republic': 'CZ',
  denmark: 'DK',
  'dominican republic': 'DO',
  dominicana: 'DO',
  ecuador: 'EC',
  egypt: 'EG',
  'el salvador': 'SV',
  england: 'GB',
  estonia: 'EE',
  ethiopia: 'ET',
  finland: 'FI',
  france: 'FR',
  gabon: 'GA',
  gambia: 'GM',
  georgia: 'GE',
  germany: 'DE',
  ghana: 'GH',
  greece: 'GR',
  guatemala: 'GT',
  guinea: 'GN',
  haiti: 'HT',
  honduras: 'HN',
  'hong kong': 'HK',
  hongkong: 'HK',
  hungary: 'HU',
  iceland: 'IS',
  india: 'IN',
  indonesia: 'ID',
  iran: 'IR',
  iraq: 'IQ',
  ireland: 'IE',
  israel: 'IL',
  italy: 'IT',
  jamaica: 'JM',
  japan: 'JP',
  jordan: 'JO',
  kazakhstan: 'KZ',
  kenya: 'KE',
  korea: 'KR',
  'south korea': 'KR',
  'korea south': 'KR',
  'republic of korea': 'KR',
  kuwait: 'KW',
  kyrgyzstan: 'KG',
  laos: 'LA',
  latvia: 'LV',
  lebanon: 'LB',
  liberia: 'LR',
  libya: 'LY',
  lithuania: 'LT',
  luxembourg: 'LU',
  macao: 'MO',
  macau: 'MO',
  macedonia: 'MK',
  'north macedonia': 'MK',
  madagascar: 'MG',
  malawi: 'MW',
  malaysia: 'MY',
  mali: 'ML',
  malta: 'MT',
  mauritania: 'MR',
  mauritius: 'MU',
  mexico: 'MX',
  moldova: 'MD',
  monaco: 'MC',
  mongolia: 'MN',
  montenegro: 'ME',
  morocco: 'MA',
  mozambique: 'MZ',
  myanmar: 'MM',
  namibia: 'NA',
  nepal: 'NP',
  netherlands: 'NL',
  holland: 'NL',
  'new zealand': 'NZ',
  nicaragua: 'NI',
  niger: 'NE',
  nigeria: 'NG',
  norway: 'NO',
  oman: 'OM',
  pakistan: 'PK',
  palestine: 'PS',
  panama: 'PA',
  'papua new guinea': 'PG',
  paraguay: 'PY',
  peru: 'PE',
  philippines: 'PH',
  poland: 'PL',
  portugal: 'PT',
  'puerto rico': 'PR',
  qatar: 'QA',
  romania: 'RO',
  russia: 'RU',
  'russian federation': 'RU',
  rwanda: 'RW',
  'saudi arabia': 'SA',
  senegal: 'SN',
  serbia: 'RS',
  'sierra leone': 'SL',
  singapore: 'SG',
  slovakia: 'SK',
  slovenia: 'SI',
  somalia: 'SO',
  'south africa': 'ZA',
  spain: 'ES',
  'sri lanka': 'LK',
  sudan: 'SD',
  sweden: 'SE',
  switzerland: 'CH',
  syria: 'SY',
  taiwan: 'TW',
  tajikistan: 'TJ',
  tanzania: 'TZ',
  thailand: 'TH',
  togo: 'TG',
  tunisia: 'TN',
  turkey: 'TR',
  turkiye: 'TR',
  turkmenistan: 'TM',
  uae: 'AE',
  'united arab emirates': 'AE',
  uganda: 'UG',
  uk: 'GB',
  'united kingdom': 'GB',
  'great britain': 'GB',
  ukraine: 'UA',
  uruguay: 'UY',
  us: 'US',
  usa: 'US',
  'united states': 'US',
  'united states of america': 'US',
  uzbekistan: 'UZ',
  venezuela: 'VE',
  vietnam: 'VN',
  'viet nam': 'VN',
  yemen: 'YE',
  zambia: 'ZM',
  zimbabwe: 'ZW',
  美国: 'US',
  英国: 'GB',
  加拿大: 'CA',
  俄罗斯: 'RU',
  乌克兰: 'UA',
  印尼: 'ID',
  印度尼西亚: 'ID',
  菲律宾: 'PH',
  越南: 'VN',
  马来西亚: 'MY',
  印度: 'IN',
  巴西: 'BR',
  阿根廷: 'AR',
  墨西哥: 'MX',
  哥伦比亚: 'CO',
  德国: 'DE',
  法国: 'FR',
  荷兰: 'NL',
  意大利: 'IT',
  西班牙: 'ES',
  波兰: 'PL',
  日本: 'JP',
  韩国: 'KR',
  中国: 'CN',
  香港: 'HK',
  台湾: 'TW',
  新加坡: 'SG',
  泰国: 'TH',
  澳大利亚: 'AU',
  土耳其: 'TR',
  埃及: 'EG',
  尼日利亚: 'NG',
  肯尼亚: 'KE',
  巴基斯坦: 'PK',
  孟加拉国: 'BD',
}

const FLAG_SPECS: Record<string, CountryFlagSpec> = {
  US: { kind: 'canton-stripes', stripeA: '#B22234', stripeB: '#FFFFFF', canton: '#3C3B6E', emblem: 'us' },
  GB: { kind: 'special', id: 'gb' },
  CA: { kind: 'v3', colors: ['#D80621', '#FFFFFF', '#D80621'], emblem: 'maple' },
  BR: { kind: 'special', id: 'br' },
  AR: { kind: 'h3', colors: ['#74ACDF', '#FFFFFF', '#74ACDF'], emblem: 'sun' },
  MX: { kind: 'v3', colors: ['#006847', '#FFFFFF', '#CE1126'], emblem: 'dot-brown' },
  CO: { kind: 'special', id: 'co' },
  CL: { kind: 'special', id: 'cl' },
  PE: { kind: 'v3', colors: ['#D91023', '#FFFFFF', '#D91023'] },
  VE: { kind: 'h3', colors: ['#FCD116', '#00247D', '#CF142B'] },
  EC: { kind: 'h3', colors: ['#FFD100', '#034EA2', '#ED1C24'] },
  BO: { kind: 'h3', colors: ['#D52B1E', '#F9E300', '#007934'] },
  PY: { kind: 'h3', colors: ['#D52B1E', '#FFFFFF', '#0038A8'] },
  DE: { kind: 'h3', colors: ['#111111', '#DD0000', '#FFCE00'] },
  FR: { kind: 'v3', colors: ['#002395', '#FFFFFF', '#ED2939'] },
  IT: { kind: 'v3', colors: ['#009246', '#FFFFFF', '#CE2B37'] },
  ES: { kind: 'h3', colors: ['#AA151B', '#F1BF00', '#AA151B'], emblem: 'band-wide' },
  NL: { kind: 'h3', colors: ['#AE1C28', '#FFFFFF', '#21468B'] },
  BE: { kind: 'v3', colors: ['#111111', '#FDDA24', '#EF3340'] },
  AT: { kind: 'h3', colors: ['#ED2939', '#FFFFFF', '#ED2939'] },
  CH: { kind: 'cross', bg: '#D52B1E', cross: '#FFFFFF', centered: true },
  PL: { kind: 'h2', colors: ['#FFFFFF', '#DC143C'] },
  CZ: { kind: 'hoist-tri', top: '#FFFFFF', bot: '#D7141A', tri: '#11457E' },
  SE: { kind: 'cross', bg: '#006AA7', cross: '#FECC00' },
  NO: { kind: 'cross', bg: '#BA0C2F', cross: '#FFFFFF', inner: '#00205B' },
  DK: { kind: 'cross', bg: '#C60C30', cross: '#FFFFFF' },
  FI: { kind: 'cross', bg: '#FFFFFF', cross: '#003580' },
  IS: { kind: 'cross', bg: '#02529C', cross: '#FFFFFF', inner: '#DC1E35' },
  IE: { kind: 'v3', colors: ['#169B62', '#FFFFFF', '#FF883E'] },
  PT: { kind: 'v2-left', leftRatio: 0.4, colors: ['#006600', '#FF0000'], emblem: 'dot-gold' },
  GR: { kind: 'canton-stripes', stripeA: '#0D5EAF', stripeB: '#FFFFFF', canton: '#0D5EAF', emblem: 'gr' },
  RO: { kind: 'v3', colors: ['#002B7F', '#FCD116', '#CE1126'] },
  MD: { kind: 'v3', colors: ['#0046AE', '#FFD200', '#CC092F'] },
  HU: { kind: 'h3', colors: ['#CD2A3E', '#FFFFFF', '#436F4D'] },
  BG: { kind: 'h3', colors: ['#FFFFFF', '#00966E', '#D62612'] },
  EE: { kind: 'h3', colors: ['#0072CE', '#111111', '#FFFFFF'] },
  LT: { kind: 'h3', colors: ['#FDB913', '#006A44', '#C1272D'] },
  LV: { kind: 'h3', colors: ['#9E3039', '#FFFFFF', '#9E3039'] },
  LU: { kind: 'h3', colors: ['#ED2939', '#FFFFFF', '#00A1DE'] },
  HR: { kind: 'h3', colors: ['#FF0000', '#FFFFFF', '#171796'] },
  RS: { kind: 'h3', colors: ['#C6363C', '#0C4076', '#FFFFFF'] },
  SK: { kind: 'h3', colors: ['#FFFFFF', '#0B4EA2', '#EE1C25'] },
  SI: { kind: 'h3', colors: ['#FFFFFF', '#005DA4', '#ED1C24'] },
  RU: { kind: 'h3', colors: ['#FFFFFF', '#0039A6', '#D52B1E'] },
  UA: { kind: 'h2', colors: ['#0057B7', '#FFD700'] },
  AM: { kind: 'h3', colors: ['#D90012', '#0033A0', '#F2A800'] },
  AZ: { kind: 'h3', colors: ['#00B5E2', '#EF3340', '#509E2F'] },
  GE: { kind: 'special', id: 'ge' },
  KZ: { kind: 'special', id: 'kz' },
  UZ: { kind: 'h3', colors: ['#1EB53A', '#FFFFFF', '#0099B5'] },
  KG: { kind: 'disc', bg: '#E8112D', disc: '#FFEF00' },
  TJ: { kind: 'h3', colors: ['#CC0000', '#FFFFFF', '#006600'] },
  ID: { kind: 'h2', colors: ['#CE1126', '#FFFFFF'] },
  MC: { kind: 'h2', colors: ['#CE1126', '#FFFFFF'] },
  PH: { kind: 'hoist-tri', top: '#0038A8', bot: '#CE1126', tri: '#FFFFFF', star: '#FCD116' },
  VN: { kind: 'star', bg: '#DA251D', star: '#FFCD00' },
  MY: { kind: 'canton-stripes', stripeA: '#CC0001', stripeB: '#FFFFFF', canton: '#010066', emblem: 'my' },
  TH: { kind: 'special', id: 'th' },
  SG: { kind: 'special', id: 'sg' },
  IN: { kind: 'h3', colors: ['#FF9933', '#FFFFFF', '#138808'], emblem: 'wheel' },
  PK: { kind: 'v2-left', leftRatio: 0.28, colors: ['#FFFFFF', '#01411C'], emblem: 'crescent-white' },
  BD: { kind: 'disc', bg: '#006A4E', disc: '#F42A41', offsetX: -1.5 },
  NP: { kind: 'special', id: 'np' },
  MM: { kind: 'h3', colors: ['#FECB00', '#34B233', '#EA2839'], emblem: 'star-gold' },
  KH: { kind: 'h3', colors: ['#032EA1', '#E00025', '#032EA1'], emblem: 'band-wide' },
  LA: { kind: 'h3', colors: ['#CE1126', '#002868', '#CE1126'], emblem: 'band-wide' },
  JP: { kind: 'disc', bg: '#FFFFFF', disc: '#BC002D' },
  KR: { kind: 'special', id: 'kr' },
  CN: { kind: 'special', id: 'cn' },
  HK: { kind: 'special', id: 'hk' },
  TW: { kind: 'special', id: 'tw' },
  AU: { kind: 'special', id: 'au' },
  NZ: { kind: 'special', id: 'nz' },
  TR: { kind: 'crescent', bg: '#E30A17', fg: '#FFFFFF' },
  TN: { kind: 'crescent', bg: '#E70013', fg: '#E70013', disc: '#FFFFFF' },
  IL: { kind: 'special', id: 'il' },
  SA: { kind: 'special', id: 'sa' },
  AE: { kind: 'arab', hoist: '#FF0000', colors: ['#00732F', '#FFFFFF', '#111111'] },
  KW: { kind: 'arab', hoist: '#111111', colors: ['#007A3D', '#FFFFFF', '#CE1126'] },
  JO: { kind: 'arab', hoist: '#CE1126', colors: ['#111111', '#FFFFFF', '#007A3D'], triangle: true },
  PS: { kind: 'arab', hoist: '#CE1126', colors: ['#111111', '#FFFFFF', '#007A3D'], triangle: true },
  SD: { kind: 'arab', hoist: '#007229', colors: ['#D21034', '#FFFFFF', '#111111'], triangle: true },
  QA: { kind: 'special', id: 'qa' },
  BH: { kind: 'special', id: 'bh' },
  EG: { kind: 'h3', colors: ['#CE1126', '#FFFFFF', '#111111'], emblem: 'sun' },
  IQ: { kind: 'h3', colors: ['#CE1126', '#FFFFFF', '#111111'] },
  YE: { kind: 'h3', colors: ['#CE1126', '#FFFFFF', '#111111'] },
  SY: { kind: 'h3', colors: ['#CE1126', '#FFFFFF', '#111111'] },
  IR: { kind: 'h3', colors: ['#239F40', '#FFFFFF', '#DA0000'] },
  LB: { kind: 'h3', colors: ['#EE161F', '#FFFFFF', '#EE161F'] },
  MA: { kind: 'star', bg: '#C1272D', star: '#006233' },
  DZ: { kind: 'v2-left', leftRatio: 0.5, colors: ['#006233', '#FFFFFF'], emblem: 'crescent-red' },
  LY: { kind: 'h3', colors: ['#E70013', '#111111', '#239E46'] },
  NG: { kind: 'v3', colors: ['#008751', '#FFFFFF', '#008751'] },
  CM: { kind: 'v3', colors: ['#007A5E', '#CE1126', '#FCD116'], emblem: 'star-gold' },
  KE: { kind: 'special', id: 'ke' },
  ZA: { kind: 'special', id: 'za' },
  GH: { kind: 'h3', colors: ['#CE1126', '#FCD116', '#006B3F'], emblem: 'star-red' },
  SN: { kind: 'v3', colors: ['#00853F', '#FDEF42', '#E31B23'], emblem: 'star-gold' },
  CI: { kind: 'v3', colors: ['#F77F00', '#FFFFFF', '#009E60'] },
  ML: { kind: 'v3', colors: ['#14B53A', '#FCD116', '#CE1126'] },
  GN: { kind: 'v3', colors: ['#CE1126', '#FCD116', '#009460'] },
  TD: { kind: 'v3', colors: ['#002664', '#FECB00', '#C60C30'] },
  ET: { kind: 'h3', colors: ['#078930', '#FCDD09', '#DA121A'] },
  GA: { kind: 'h3', colors: ['#009E60', '#FCD116', '#3A75C4'] },
  SL: { kind: 'h3', colors: ['#1EB53A', '#FFFFFF', '#0072C6'] },
  SO: { kind: 'star', bg: '#4189DD', star: '#FFFFFF' },
  LR: { kind: 'canton-stripes', stripeA: '#BF0A30', stripeB: '#FFFFFF', canton: '#002868', emblem: 'lr' },
  GT: { kind: 'v3', colors: ['#4997D0', '#FFFFFF', '#4997D0'] },
  SV: { kind: 'h3', colors: ['#0F47AF', '#FFFFFF', '#0F47AF'] },
  HN: { kind: 'h3', colors: ['#0073CF', '#FFFFFF', '#0073CF'] },
  NI: { kind: 'h3', colors: ['#0067C6', '#FFFFFF', '#0067C6'] },
}

export function resolveCountryIso2(countryName?: string, countryCode?: string): string {
  const rawName = String(countryName || '').trim()
  const rawCode = String(countryCode || '').trim()

  if (/^[a-zA-Z]{2}$/.test(rawCode)) {
    const upper = rawCode.toUpperCase()
    return upper === 'UK' ? 'GB' : upper
  }

  if (rawName) {
    const normalized = rawName
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .replace(/[()[\],.]+/g, ' ')
      .replace(/\s+/g, ' ')
      .trim()

    if (COUNTRY_NAME_TO_ISO[normalized]) {
      return COUNTRY_NAME_TO_ISO[normalized]!
    }

    // Handle slash-separated aliases such as "United States/USA", "United Kingdom/England"
    const segments = normalized.split('/').map((s) => s.trim()).filter(Boolean)
    for (const seg of segments) {
      if (COUNTRY_NAME_TO_ISO[seg]) {
        return COUNTRY_NAME_TO_ISO[seg]!
      }
    }

    // Substring match for longer upstream names like "United States (Virtual)" or "Russia (MTS)"
    for (const [key, iso] of Object.entries(COUNTRY_NAME_TO_ISO)) {
      if (key.length >= 4 && normalized.includes(key)) {
        return iso
      }
    }
  }

  return ''
}

export function resolveCountryFlagSpec(countryName?: string, countryCode?: string): {
  iso2: string
  spec: CountryFlagSpec
} {
  const iso2 = resolveCountryIso2(countryName, countryCode)
  if (iso2 && FLAG_SPECS[iso2]) {
    return { iso2, spec: FLAG_SPECS[iso2]! }
  }
  const fallbackLabel =
    iso2 ||
    String(countryName || countryCode || '??')
      .replace(/[^a-zA-Z0-9\u4e00-\u9fff]/g, '')
      .slice(0, 2)
      .toUpperCase() ||
    'GL'
  return {
    iso2,
    spec: { kind: 'fallback', label: fallbackLabel },
  }
}
