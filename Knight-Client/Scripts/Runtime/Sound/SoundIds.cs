#nullable enable

namespace SepCore.Runtime.Sound;

/// <summary>背景音乐配置编号（与 Luban 表 TbMusicConfig 一一对应）。</summary>
public enum MusicId : int
{
    None = 0,
    Menu = 1,
    Dungeon = 2,
    Boss = 3,
    Credit = 4,
}

/// <summary>游戏内音效配置编号（与 Luban 表 TbSoundConfig 一一对应）。</summary>
public enum SoundId : int
{
    None = 0,
    Hit = 10001,
    Shoot = 10002,
    Skill = 10003,
    MeleeSlash = 10004,
    MeleeLightsaber = 10005,
    MeleeThrust = 10006,
    MeleeThunder = 10007,
    Deflect = 10008,
    Bounce = 10009,
    Heal = 10010,
    Buff = 10011,
    DoorOpen = 10012,
    Victory = 10013,
    Defeat = 10014,
    Fireball = 10015,
    Magic1 = 10016,
    Magic2 = 10017,
    Magic5 = 10018,
}

/// <summary>界面音效配置编号（与 Luban 表 TbUISoundConfig 一一对应）。</summary>
public enum UISoundId : int
{
    None = 0,
    Hover = 10000,
    Click = 10001,
}
