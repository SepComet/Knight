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

export interface EnemyMeta {
  id: number
  codeName: string
  displayName: string
  sprite: string
  isBoss: boolean
  color: string
}

export interface BossMeta {
  id: number
  displayName: string
  codeName: string
  sprite: string
  color: string
}

export const CHARACTERS: Record<number, CharacterMeta> = {
  1: {
    id: 1,
    codeName: 'Knight',
    displayName: '骑士',
    sprite: '/sprites/char_1.png',
    color: '#F2B84B',
    skillName: '烈焰战旗',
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
    skillName: '弱点信标',
    baseHp: 85,
    baseShield: 40,
    baseEnergy: 180,
  },
  3: {
    id: 3,
    codeName: 'Mage',
    displayName: '法师',
    sprite: '/sprites/char_3.png',
    color: '#8B5CF6',
    skillName: '奥术棱镜',
    baseHp: 80,
    baseShield: 50,
    baseEnergy: 260,
  },
  4: {
    id: 4,
    codeName: 'Priest',
    displayName: '牧师',
    sprite: '/sprites/char_4.png',
    color: '#39C5CF',
    skillName: '共鸣圣光阵',
    baseHp: 90,
    baseShield: 50,
    baseEnergy: 220,
  },
  5: {
    id: 5,
    codeName: 'Paladin',
    displayName: '圣骑士',
    sprite: '/sprites/char_5.png',
    color: '#F59E0B',
    skillName: '单向转换光盾',
    baseHp: 60,
    baseShield: 100,
    baseEnergy: 140,
  },
  6: {
    id: 6,
    codeName: 'Assassin',
    displayName: '刺客',
    sprite: '/sprites/char_6.png',
    color: '#F43F5E',
    skillName: '暗影裂隙',
    baseHp: 95,
    baseShield: 50,
    baseEnergy: 180,
  },
}

export const CHARACTER_LIST: CharacterMeta[] = [1, 2, 3, 4, 5, 6].map((id) => CHARACTERS[id])

export const WEAPONS: Record<number, WeaponMeta> = {
  1: { id: 1, codeName: 'Rifle', displayName: '突击步枪', sprite: '/sprites/weapon_1.png', rarity: 2 },
  2: { id: 2, codeName: 'Shotgun', displayName: '战术霰弹枪', sprite: '/sprites/weapon_2.png', rarity: 2 },
  3: { id: 3, codeName: 'Burst', displayName: '脉冲连发枪', sprite: '/sprites/weapon_3.png', rarity: 3 },
  4: { id: 4, codeName: 'Grenade', displayName: '榴弹发射器', sprite: '/sprites/weapon_4.png', rarity: 4 },
  5: { id: 5, codeName: 'Sniper', displayName: '穿透狙击枪', sprite: '/sprites/weapon_5.png', rarity: 4 },
  6: { id: 6, codeName: 'SMG', displayName: '高速冲锋枪', sprite: '/sprites/weapon_6.png', rarity: 2 },
  7: { id: 7, codeName: 'Plasma', displayName: '反弹等离子炮', sprite: '/sprites/weapon_7.png', rarity: 4 },
  8: { id: 8, codeName: 'Pistol', displayName: '制式手枪', sprite: '/sprites/weapon_8.png', rarity: 1 },
  9: { id: 9, codeName: 'ElementStaff', displayName: '元素法杖', sprite: '/sprites/weapon_9.png', rarity: 3 },
  10: { id: 10, codeName: 'Gatling', displayName: '加特林机枪', sprite: '/sprites/weapon_10.png', rarity: 5 },
  11: { id: 11, codeName: 'IronSword', displayName: '铁剑', sprite: '/sprites/weapon_11.png', rarity: 1 },
  12: { id: 12, codeName: 'LightsaberBlue', displayName: '光剑·蓝', sprite: '/sprites/weapon_12.png', rarity: 4 },
  13: { id: 13, codeName: 'KnightLance', displayName: '骑士长枪', sprite: '/sprites/weapon_13.png', rarity: 2 },
  14: { id: 14, codeName: 'ThunderSpear', displayName: '雷电长矛', sprite: '/sprites/weapon_14.png', rarity: 5 },
  15: { id: 15, codeName: 'CompositeBow', displayName: '复合长弓', sprite: '/sprites/weapon_5.png', rarity: 3 },
  16: { id: 16, codeName: 'PulseLaser', displayName: '脉冲激光枪', sprite: '/sprites/weapon_7.png', rarity: 4 },
  17: { id: 17, codeName: 'FrostFlamer', displayName: '凛冬喷射器', sprite: '/sprites/weapon_2.png', rarity: 3 },
  18: { id: 18, codeName: 'BoomerangBlade', displayName: '回旋飞刃', sprite: '/sprites/weapon_12.png', rarity: 4 },
  19: { id: 19, codeName: 'VenomMine', displayName: '感应毒雷', sprite: '/sprites/weapon_4.png', rarity: 3 },
  20: { id: 20, codeName: 'QuakeHammer', displayName: '震地重锤', sprite: '/sprites/weapon_14.png', rarity: 4 },
  21: { id: 21, codeName: 'HolyMedicGun', displayName: '圣光医疗枪', sprite: '/sprites/weapon_9.png', rarity: 3 },
  22: { id: 22, codeName: 'GravityGun', displayName: '引力牵引枪', sprite: '/sprites/weapon_7.png', rarity: 4 },
  23: { id: 23, codeName: 'FlareGun', displayName: '标记信号枪', sprite: '/sprites/weapon_8.png', rarity: 2 },
}

export const WEAPON_LIST: WeaponMeta[] = Object.values(WEAPONS).sort((a, b) => a.id - b.id)

export const PICKUP_WEAPON_BASE = 100

export const ELEMENT_STATUS_FLAGS: ReadonlyArray<{ bit: number; label: string }> = [
  { bit: 1, label: '灼烧' },
  { bit: 2, label: '冰冻' },
  { bit: 4, label: '感电' },
  { bit: 8, label: '中毒' },
  { bit: 16, label: '眩晕' },
]

export function formatElementMask(mask?: number): string {
  const n = typeof mask === 'number' && Number.isFinite(mask) ? Math.trunc(mask) : 0
  if (n <= 0) return '无'
  const parts: string[] = []
  let covered = 0
  for (const flag of ELEMENT_STATUS_FLAGS) {
    if ((n & flag.bit) !== 0) {
      parts.push(flag.label)
      covered |= flag.bit
    }
  }
  const rest = n & ~covered
  if (rest !== 0) {
    parts.push(`0x${rest.toString(16)}`)
  }
  return parts.length ? parts.join(' / ') : '无'
}

export const ENEMIES: Record<number, EnemyMeta> = {
  1: { id: 1, codeName: 'Melee', displayName: '近战追击怪', sprite: '/sprites/enemy_1.png', isBoss: false, color: '#4CD137' },
  2: { id: 2, codeName: 'Ranged', displayName: '远程射手', sprite: '/sprites/enemy_2.png', isBoss: false, color: '#9B59B6' },
  3: { id: 3, codeName: 'Elite', displayName: '精英近战卫士', sprite: '/sprites/enemy_3.png', isBoss: false, color: '#E67E22' },
  4: { id: 4, codeName: 'Sniper', displayName: '远程狙击手', sprite: '/sprites/enemy_4.png', isBoss: false, color: '#38BDF8' },
  5: { id: 5, codeName: 'Turret', displayName: '散射炮台', sprite: '/sprites/enemy_5.png', isBoss: false, color: '#F97316' },
  6: { id: 6, codeName: 'Kamikaze', displayName: '自爆冲锋怪', sprite: '/sprites/enemy_6.png', isBoss: false, color: '#EF4444' },
  7: { id: 7, codeName: 'Priest', displayName: '召唤祭司', sprite: '/sprites/enemy_7.png', isBoss: false, color: '#2DD4BF' },
  101: { id: 101, codeName: 'BossLord', displayName: '地牢领主', sprite: '/sprites/enemy_101.png', isBoss: true, color: '#E5534B' },
  102: { id: 102, codeName: 'BossVoidArchmage', displayName: '虚空大法师', sprite: '/sprites/enemy_102.png', isBoss: true, color: '#8B5CF6' },
}

export const BOSSES: Record<number, BossMeta> = {
  101: { id: 101, codeName: 'BossLord', displayName: '地牢领主', sprite: '/sprites/enemy_101.png', color: '#E5534B' },
  102: { id: 102, codeName: 'BossVoidArchmage', displayName: '虚空大法师', sprite: '/sprites/enemy_102.png', color: '#8B5CF6' },
}

export const MAX_CHARACTER_LEVEL = 7

export interface FieldKindMeta {
  kindId: number
  label: string
  color: string
  fill: string
}

const FIELD_KIND_META: Record<number, FieldKindMeta> = {
  1: { kindId: 1, label: '烈焰战旗', color: '#F97316', fill: 'rgba(249,115,22,0.16)' },
  2: { kindId: 2, label: '奥术棱镜', color: '#8B5CF6', fill: 'rgba(139,92,246,0.18)' },
  3: { kindId: 3, label: '共鸣圣光阵', color: '#39C5CF', fill: 'rgba(57,197,207,0.15)' },
  4: { kindId: 4, label: '转换光盾', color: '#F59E0B', fill: 'rgba(245,158,11,0.18)' },
  5: { kindId: 5, label: '暗影残像', color: '#F43F5E', fill: 'rgba(244,63,94,0.16)' },
}

const FIELD_KIND_NAME_TO_ID: Record<string, number> = {
  field_flame_banner: 1,
  flame_banner: 1,
  field_arcane_prism: 2,
  arcane_prism: 2,
  field_resonance_aura: 3,
  resonance_aura: 3,
  field_conversion_shield: 4,
  conversion_shield: 4,
  field_shadow_clone: 5,
  shadow_clone: 5,
}

export function getFieldKindMeta(kind?: number | string): FieldKindMeta {
  if (typeof kind === 'number' && FIELD_KIND_META[kind]) {
    return FIELD_KIND_META[kind]
  }
  if (typeof kind === 'string') {
    const id = FIELD_KIND_NAME_TO_ID[kind.trim().toLowerCase()]
    if (id && FIELD_KIND_META[id]) return FIELD_KIND_META[id]
  }
  return { kindId: 0, label: kind ? `交互物(${kind})` : '战场交互物', color: '#94A3B8', fill: 'rgba(148,163,184,0.14)' }
}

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

export function getEnemyMeta(id?: number): EnemyMeta {
  if (id && ENEMIES[id]) return ENEMIES[id]
  return {
    id: id ?? 0,
    codeName: `Enemy#${id ?? 0}`,
    displayName: id ? `怪物 #${id}` : '未知怪物',
    sprite: '/sprites/enemy_1.png',
    isBoss: Boolean(id && id >= 100),
    color: '#94A3B8',
  }
}

export function getBossName(id?: number): string {
  if (!id) return '未遭遇 Boss'
  return BOSSES[id]?.displayName ?? `Boss #${id}`
}

export function getBossSprite(id?: number): string | null {
  if (!id) return null
  return BOSSES[id]?.sprite ?? null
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
  gm_airdrop: 'GM 空投补给',
  gm_clear_enemies: 'GM 一键清怪',
  gm_boss_phase2: 'GM 触发 Boss 狂暴',
  gm_kick: 'GM 踢出房间成员',
  netem_set: '弱网参数注入',
  clear_netem_metrics: '清空弱网遥测样本',
  loadtest_start: '启动并发压测',
  loadtest_stop: '停止并发压测',
  update_config: '热更数值配置',
  delete_config: '还原默认配置',
  reset_config: '还原默认配置',
  reset_all_config: '清空全部热更覆盖',
  delete_all_config: '清空全部热更覆盖',
  clear_all_config: '清空全部热更覆盖',
  admin_login: '管理员登录',
  admin_logout: '管理员登出',
}

export interface AirdropItemOption {
  configId: number
  label: string
  category: 'potion' | 'weapon'
  detail: string
  sprite: string
}

export const AIRDROP_ITEMS: AirdropItemOption[] = [
  { configId: 2, label: '大生命药水', category: 'potion', detail: '+70 HP', sprite: '/sprites/icon_hp.png' },
  { configId: 4, label: '大能量药水', category: 'potion', detail: '+150 能量', sprite: '/sprites/icon_energy.png' },
  { configId: 5, label: '复原药水', category: 'potion', detail: '+40 HP / +80 能量', sprite: '/sprites/icon_shield.png' },
  ...WEAPON_LIST.map<AirdropItemOption>((w) => ({
    configId: PICKUP_WEAPON_BASE + w.id,
    label: `武器箱 · ${w.displayName}`,
    category: 'weapon',
    detail: `Weapon #${w.id}`,
    sprite: w.sprite,
  })),
]

export interface RoomRoleMeta {
  key: string
  label: string
  short: string
  color: string
  bg: string
  border: string
}

export const ROOM_ROLE_META: Record<string, RoomRoleMeta> = {
  start: { key: 'start', label: '起点房', short: '起', color: '#3FB950', bg: 'rgba(63,185,80,0.18)', border: '#3FB950' },
  normal: { key: 'normal', label: '普通战', short: '战', color: '#94A3B8', bg: 'rgba(148,163,184,0.14)', border: '#475569' },
  supply: { key: 'supply', label: '补给房', short: '补', color: '#58A6FF', bg: 'rgba(88,166,255,0.18)', border: '#58A6FF' },
  elite: { key: 'elite', label: '精英房', short: '精', color: '#F97316', bg: 'rgba(249,115,22,0.2)', border: '#F97316' },
  boss: { key: 'boss', label: 'Boss 房', short: '王', color: '#E5534B', bg: 'rgba(229,83,75,0.22)', border: '#E5534B' },
  shop: { key: 'shop', label: '商店房', short: '商', color: '#F2B84B', bg: 'rgba(242,184,75,0.2)', border: '#F2B84B' },
  ore: { key: 'ore', label: '矿石房', short: '矿', color: '#39C5CF', bg: 'rgba(57,197,207,0.2)', border: '#39C5CF' },
  portal: { key: 'portal', label: '传送门', short: '门', color: '#8B5CF6', bg: 'rgba(139,92,246,0.22)', border: '#8B5CF6' },
}

const ROOM_ROLE_ID_TO_KEY: Record<number, string> = {
  0: 'start',
  1: 'normal',
  2: 'supply',
  3: 'elite',
  4: 'boss',
  5: 'shop',
  6: 'ore',
  7: 'portal',
}

export function getRoomRoleMeta(role?: number | string, roleName?: string): RoomRoleMeta {
  const fromName = roleName?.trim().toLowerCase()
  if (fromName && ROOM_ROLE_META[fromName]) return ROOM_ROLE_META[fromName]
  if (typeof role === 'string') {
    const key = role.trim().toLowerCase()
    if (ROOM_ROLE_META[key]) return ROOM_ROLE_META[key]
  }
  if (typeof role === 'number' && ROOM_ROLE_ID_TO_KEY[role]) {
    return ROOM_ROLE_META[ROOM_ROLE_ID_TO_KEY[role]]
  }
  return {
    key: 'unknown',
    label: roleName || String(role ?? '未知'),
    short: '?',
    color: '#64748B',
    bg: 'rgba(100,116,139,0.14)',
    border: '#475569',
  }
}

export function getItemSprite(itemId: number): string {
  if (itemId === 1 || itemId === 2) return '/sprites/icon_hp.png'
  if (itemId === 3 || itemId === 4 || itemId === 13) return '/sprites/icon_energy.png'
  if (itemId === 5) return '/sprites/icon_shield.png'
  if (itemId === 11 || itemId === 12) return '/sprites/icon_coin_gold.png'
  if (itemId === 31 || itemId === 32) return '/sprites/chest.png'
  const weapon = WEAPONS[itemId - PICKUP_WEAPON_BASE]
  if (weapon) return weapon.sprite
  return '/sprites/chest.png'
}

export function getPickupDisplayName(configId: number): string {
  const map: Record<number, string> = {
    1: '小血瓶',
    2: '大血瓶',
    3: '小蓝瓶',
    4: '大蓝瓶',
    5: '复原药水',
    11: '小金币',
    12: '大金币',
    13: '能量球',
    31: '奖励宝箱',
    32: '武器宝箱',
  }
  if (map[configId]) return map[configId]
  const weapon = WEAPONS[configId - PICKUP_WEAPON_BASE]
  if (weapon) {
    return `${weapon.displayName}箱`
  }
  return `掉落 #${configId}`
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
