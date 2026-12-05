#nullable enable
using System;
using System.Collections.Generic;
using System.Linq;
using SepCore.Battle;
using SepCore.UI.Auth.Services;

namespace SepCore.UI.Rooms;

public sealed record WaitingPlayer(
    string Id,
    string Name,
    string Role = "",
    bool IsReady = false,
    uint CharacterId = 0,
    uint WeaponId = 0,
    int CharacterLevel = 1);

public sealed record RoomChatMessage(
    ulong SenderUid,
    string SenderName,
    string Content,
    long TimestampMs);

/// <summary>UI-only waiting-room snapshot. It does not represent server authority.</summary>
public sealed class WaitingRoomModel
{
    public static int MaxChatMessages => GameCatalog.Global.MaxChatHistoryMessages;

    private readonly List<RoomChatMessage> _chatMessages = new();
    private readonly Dictionary<uint, int> _ownedCharacters = new() { [GameCatalog.DefaultCharacterId] = 1 };

    public string RoomCode { get; private set; } = "";
    public string LocalPlayerId { get; private set; } = "";
    public bool IsHost { get; private set; }
    public IReadOnlyList<WaitingPlayer> Players { get; private set; } = Array.Empty<WaitingPlayer>();
    public IReadOnlyList<RoomChatMessage> ChatMessages => _chatMessages;
    public IReadOnlyDictionary<uint, int> OwnedCharacters => _ownedCharacters;

    public WaitingPlayer? LocalPlayer => Players.FirstOrDefault(p => p.Id == LocalPlayerId);
    public bool LocalReady => LocalPlayer?.IsReady == true;
    public uint LocalCharacterId => LocalPlayer is { CharacterId: > 0 } p ? p.CharacterId : GameCatalog.DefaultCharacterId;
    public uint LocalWeaponId => LocalPlayer is { WeaponId: > 0 } p ? p.WeaponId : GameCatalog.DefaultWeaponId;
    public int LocalCharacterLevel => LocalPlayer is { CharacterLevel: > 0 } p ? p.CharacterLevel : 1;
    public bool CanStart => IsHost && Players.Count > 0 && Players.Any(p => p.Id == LocalPlayerId) && Players.All(p => p.IsReady);

    public void SetPlayers(string roomCode, string localPlayerId, bool isHost, IEnumerable<WaitingPlayer> players)
    {
        var maxParty = GameCatalog.Global.MaxPlayerPartySize;
        var snapshot = players.Take(maxParty + 1).ToArray();
        if (snapshot.Length > maxParty || snapshot.Select(p => p.Id).Distinct().Count() != snapshot.Length)
            throw new ArgumentException($"Waiting-room players must be unique and no more than {maxParty}.", nameof(players));
        RoomCode = roomCode;
        LocalPlayerId = localPlayerId;
        IsHost = isHost;
        Players = Array.AsReadOnly(snapshot);
    }

    public bool SetReady(bool ready)
    {
        if (!Players.Any(p => p.Id == LocalPlayerId) || LocalReady == ready) return false;
        Players = Array.AsReadOnly(Players.Select(p => p.Id == LocalPlayerId ? p with { IsReady = ready } : p).ToArray());
        return true;
    }

    public void SetOwnedCharacters(IEnumerable<OwnedCharacterData> owned)
    {
        _ownedCharacters.Clear();
        _ownedCharacters[GameCatalog.DefaultCharacterId] = 1;
        foreach (var ch in owned)
        {
            if (ch.CharacterId > 0)
                _ownedCharacters[ch.CharacterId] = Math.Max(1, ch.Level);
        }
    }

    public bool IsCharacterOwned(uint characterId)
        => characterId == GameCatalog.DefaultCharacterId || _ownedCharacters.ContainsKey(characterId);

    public int GetOwnedCharacterLevel(uint characterId)
        => _ownedCharacters.TryGetValue(characterId, out var lv) ? lv : 1;

    public void AddChatMessage(RoomChatMessage message)
    {
        _chatMessages.Add(message);
        if (_chatMessages.Count > MaxChatMessages)
            _chatMessages.RemoveRange(0, _chatMessages.Count - MaxChatMessages);
    }

    public void ClearChat()
    {
        _chatMessages.Clear();
    }
}
