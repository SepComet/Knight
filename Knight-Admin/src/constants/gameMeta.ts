export interface CharacterMeta {
  id: number
  codeName: string
  displayName: string
  sprite: string
  color: string
  skillName: string
  baseHp: number
  baseShield: number
  baseEnergy: number
}

export interface WeaponMeta {
  id: number
  codeName: string
  displayName: string
  sprite: string
  rarity: number
}

export interface BossMeta {
  id: number
  displayName: string
  codeName: string
  color: string
}

export const CHARACTERS: Record<number, CharacterMeta> = {
  1: {
    id: 1,
    codeName: 'Knight',
    displayName: '骑士',
    sprite: '/sprites/char_1.png',
    color: '#F2B84B',
    skillName: '冲刺闪避斩',
    baseHp: 120,
    baseShield: 60,
    baseEnergy: 180,
  },
  2: {
    id: 2,
    codeName: 'Ranger',
    displayName: '游侠',
    sprite: '/sprites/char_2.png',
    color: '#3FB950',
    skillName: '圣盾守护',
    baseHp: 95,
    baseShield: 40,
    baseEnergy: 180,
  },
  3: {
    id: 3,
    codeName: 'Mage',
    displayName: '法师',
    sprite: '/sprites/char_3.png',
    color: '#8B5CF6',
    skillName: '奥术新星',
    baseHp: 90,
    baseShield: 50,
    baseEnergy: 260,
  },
  4: {
    id: 4,
    codeName: 'Priest',
    displayName: '牧师',
    sprite: '/sprites/char_4.png',
    color: '#39C5CF',
    skillName: '群体治疗光环',
    baseHp: 110,
    baseShield: 50,
    baseEnergy: 220,
  },
}

export const CHARACTER_LIST: CharacterMeta[] = [1, 2, 3, 4].map((id) => CHARACTERS[id])

export const WEAPONS: Record<number, WeaponMeta> = {
  1: { id: 1, codeName: 'Rifle', displayName: '突击步枪', sprite: '/sprites/weapon_1.png', rarity: 2 },
  2: { id: 2, codeName: 'Shotgun', displayName: '战术霰弹枪', sprite: '/sprites/weapon_2.png', rarity: 2 },
  3: { id: 3, codeName: 'Burst', displayName: '脉冲连发枪', sprite: '/sprites/weapon_3.png', rarity: 3 },
  4: { id: 4, codeName: 'Grenade', displayName: '榴弹发射器', sprite: '/sprites/weapon_4.png', rarity: 4 },
  5: { id: 5, codeName: 'Sniper', displayName: '穿透狙击枪', sprite: '/sprites/weapon_5.png', rarity: 4 },
  6: { id: 6, codeName: 'SMG', displayName: '高速冲锋枪', sprite: '/sprites/weapon_6.png', rarity: 2 },
  7: { id: 7, codeName: 'Plasma', displayName: '等离子激光炮', sprite: '/sprites/weapon_7.png', rarity: 4 },
}

export const BOSSES: Record<number, BossMeta> = {
  101: { id: 101, codeName: 'BossLord', displayName: '地牢领主', color: '#E5534B' },
  102: { id: 102, codeName: 'BossVoidArchmage', displayName: '虚空大法师', color: '#8B5CF6' },
}

export const MAX_CHARACTER_LEVEL = 5

export function getCharacterMeta(id?: number): CharacterMeta {
  if (id && CHARACTERS[id]) return CHARACTERS[id]
  return {
    id: id ?? 0,
    codeName: `Char#${id ?? 0}`,
    displayName: id ? `角色 #${id}` : '未知角色',
    sprite: '/sprites/char_1.png',
    color: '#58A6FF',
    skillName: '-',
    baseHp: 100,
    baseShield: 50,
    baseEnergy: 180,
  }
}

export function getWeaponMeta(id?: number): WeaponMeta {
  if (id && WEAPONS[id]) return WEAPONS[id]
  return {
    id: id ?? 0,
    codeName: `Weapon#${id ?? 0}`,
    displayName: id ? `武器 #${id}` : '未知武器',
    sprite: '/sprites/weapon_1.png',
    rarity: 1,
  }
}

export function getBossName(id?: number): string {
  if (!id) return '未遭遇 Boss'
  return BOSSES[id]?.displayName ?? `Boss #${id}`
}

export const COIN_SOURCE_LABELS: Record<string, { label: string; colorClass: string }> = {
  match_reward: { label: '对局结算', colorClass: 'text-healthy bg-healthy/15 border-healthy/30' },
  admin_adjust: { label: '运营调整', colorClass: 'text-gold bg-gold/15 border-gold/30' },
  unlock_char: { label: '解锁角色', colorClass: 'text-gems bg-gems/15 border-gems/30' },
  upgrade_char: { label: '角色升级', colorClass: 'text-shield bg-shield/15 border-shield/30' },
}

export const AUDIT_ACTION_LABELS: Record<string, string> = {
  adjust_coins: '调整蓝币',
  set_character: '角色解锁/改级',
  ban_user: '封禁/解封账号',
  unban_user: '解封账号',
  force_close_room: '强制关闭房间',
  netem_set: '弱网参数注入',
  update_config: '热更运行时参数',
  delete_config: '还原默认参数',
  reset_config: '还原默认参数',
  admin_login: '管理员登录',
  admin_logout: '管理员登出',
}

export const REASON_CHIPS = [
  '测试发放',
  '平衡性热调',
  '异常卡死清理',
  '弱网对比实验',
  '违规行为处置',
  '补偿误扣资产',
]

export const NETEM_PRESETS = [
  {
    key: 'lan',
    name: '理想内网',
    subtitle: '0ms / 0ms / 0%',
    delay_ms: 0,
    jitter_ms: 0,
    loss_percent: 0,
    direction: 'both' as const,
    accent: 'healthy',
  },
  {
    key: '4g',
    name: '正常 4G',
    subtitle: '50ms / 10ms / 1%',
    delay_ms: 50,
    jitter_ms: 10,
    loss_percent: 1,
    direction: 'both' as const,
    accent: 'shield',
  },
  {
    key: 'subway',
    name: '弱网地铁',
    subtitle: '100ms / 25ms / 3%',
    delay_ms: 100,
    jitter_ms: 25,
    loss_percent: 3,
    direction: 'both' as const,
    accent: 'gold',
  },
  {
    key: 'extreme',
    name: '极端恶劣',
    subtitle: '200ms / 40ms / 5%',
    delay_ms: 200,
    jitter_ms: 40,
    loss_percent: 5,
    direction: 'both' as const,
    accent: 'hp',
  },
]
