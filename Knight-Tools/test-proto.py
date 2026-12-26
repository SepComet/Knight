"""Schema/serialization regression tests, not a server-side validation implementation.

Run from any directory with protoc on PATH and protobuf installed:
    python3 Knight-Tools/test-proto.py
"""

from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

from google.protobuf import descriptor_pb2, descriptor_pool, message_factory


ROOT = Path(__file__).resolve().parents[1]
PROTO_VERSION = 21

# MsgId numbers and Envelope tags are independent wire namespaces; preserve both.
MESSAGES = {
    "handshake_req": (1, 10), "handshake_ack": (2, 11),
    "heartbeat": (3, 12), "error": (4, 13),
    "create_room_req": (32, 20), "join_room_req": (33, 21),
    "leave_room": (34, 22), "set_ready": (35, 23),
    "start_game": (36, 24), "room_state_push": (37, 25),
    "game_start": (38, 26), "get_room_list_req": (39, 27),
    "get_room_list_resp": (40, 28), "set_loadout": (41, 29),
    "room_chat_req": (42, 42), "room_chat_push": (43, 43),
    "entity_spawn": (64, 30), "entity_despawn": (65, 31),
    "damage_event": (66, 32), "door_state": (67, 33),
    "room_transition": (68, 34), "room_loaded": (69, 35),
    "item_picked": (70, 36), "player_left": (71, 37),
    "game_result": (72, 38), "skill_event": (73, 39),
    "melee_event": (74, 46), "floor_layout": (75, 44),
    "pickup_rejected": (76, 45), "wave_warning": (77, 47),
    "combo_event": (78, 48), "beam_event": (79, 49),
    "telegraph_event": (80, 50), "talent_offer": (81, 51),
    "talent_select": (82, 52), "talent_progress": (83, 53),
    "snapshot": (96, 40), "input_batch": (97, 41),
}


class ProtocolTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        protoc = shutil.which("protoc")
        if not protoc:
            raise RuntimeError("protoc must be installed and on PATH")
        with tempfile.TemporaryDirectory(prefix="knight-descriptor-") as temp:
            output = Path(temp) / "knight.pb"
            subprocess.run([
                protoc, f"-I{ROOT / 'Knight-Proto'}",
                f"--descriptor_set_out={output}", "knight.proto",
            ], check=True)
            files = descriptor_pb2.FileDescriptorSet.FromString(output.read_bytes())
        cls.schema = files.file[0]
        cls.pool = descriptor_pool.DescriptorPool()
        cls.pool.Add(cls.schema)

    def message(self, name, **fields):
        descriptor = self.pool.FindMessageTypeByName(f"knight.{name}")
        return message_factory.GetMessageClass(descriptor)(**fields)

    def round_trip(self, message):
        result = type(message).FromString(message.SerializeToString())
        self.assertEqual(result, message)
        return result

    def test_language_options(self):
        self.assertEqual(self.schema.package, "knight")
        self.assertEqual(self.schema.syntax, "proto3")
        self.assertEqual(self.schema.options.csharp_namespace, "SepCore.Definition")
        self.assertEqual(self.schema.options.go_package, "knight-server/protogen")

    def test_message_ids_and_envelope_tags(self):
        ids = self.pool.FindEnumTypeByName("knight.MsgId").values_by_name
        payload = self.message("Envelope").DESCRIPTOR.oneofs_by_name["payload"]
        self.assertEqual(set(ids), {"MSG_NONE"} | {
            f"MSG_{name.upper()}" for name in MESSAGES
        })
        self.assertEqual({field.name for field in payload.fields}, set(MESSAGES))
        for name, (msg_id, tag) in MESSAGES.items():
            with self.subTest(message=name):
                self.assertEqual(ids[f"MSG_{name.upper()}"].number, msg_id)
                envelope = self.message("Envelope", msg_id=msg_id)
                getattr(envelope, name).SetInParent()  # Includes empty commands.
                self.assertEqual(envelope.DESCRIPTOR.fields_by_name[name].number, tag)
                self.assertEqual(self.round_trip(envelope).WhichOneof("payload"), name)

    def test_oneof_selects_exactly_one_payload(self):
        envelope = self.message("Envelope", msg_id=3)
        envelope.heartbeat.SetInParent()
        envelope.handshake_req.proto_version = PROTO_VERSION
        self.assertFalse(envelope.HasField("heartbeat"))
        self.assertEqual(envelope.WhichOneof("payload"), "handshake_req")
        # msg_id is a separate field: receivers must still validate its match.
        self.assertEqual(envelope.msg_id, 3)

    def test_entity_core_and_d1_fields_preserve_tags_and_types(self):
        field_type = descriptor_pb2.FieldDescriptorProto
        required = {
            "entity_id": (1, field_type.TYPE_UINT32),
            "type": (2, field_type.TYPE_ENUM),
            "pos_x": (3, field_type.TYPE_FLOAT),
            "pos_y": (4, field_type.TYPE_FLOAT),
            "facing": (5, field_type.TYPE_FLOAT),
            "state": (6, field_type.TYPE_ENUM),
            "hp": (7, field_type.TYPE_INT32),
            "player_uid": (8, field_type.TYPE_UINT64),
            "config_id": (9, field_type.TYPE_UINT32),
            "projectile_enhance": (30, field_type.TYPE_ENUM),
            "enhance_flags": (31, field_type.TYPE_UINT32),
            "downed_ratio": (32, field_type.TYPE_FLOAT),
            "revive_ratio": (33, field_type.TYPE_FLOAT),
            "element_status_mask": (34, field_type.TYPE_UINT32),
            "charge_ratio": (35, field_type.TYPE_FLOAT),
            "linked_target_id": (36, field_type.TYPE_UINT32),
            "boss_mech_flags": (37, field_type.TYPE_UINT32),
        }
        actual = {f.name: (f.number, f.type) for f in self.message("EntityState").DESCRIPTOR.fields}
        for name, spec in required.items():
            self.assertEqual(actual.get(name), spec, f"EntityState.{name} mismatch")

    def test_snapshot_contains_player_identity_and_d1_downed_state(self):
        uid = (1 << 63) + 17
        snapshot = self.message("Snapshot", tick=30, last_input_seq=29, entities=[
            {"entity_id": 7, "type": 1, "player_uid": uid, "config_id": 1,
             "pos_x": 1.25, "pos_y": -2.5, "hp": 0, "state": 6,
             "downed_ratio": 0.75, "revive_ratio": 0.4},
            {"entity_id": 8, "type": 4, "config_id": 1, "enhance_flags": 19},
        ])
        decoded = self.round_trip(snapshot)
        self.assertEqual(decoded.entities[0].player_uid, uid)
        self.assertEqual(decoded.entities[0].state, 6)
        self.assertAlmostEqual(decoded.entities[0].downed_ratio, 0.75)
        self.assertAlmostEqual(decoded.entities[0].revive_ratio, 0.4)
        self.assertEqual(decoded.entities[1].enhance_flags, 19)

    def test_d1_wave_warning_and_combo_event_round_trips(self):
        wave_env = self.message("Envelope", msg_id=77, wave_warning={
            "wave_index": 2,
            "total_waves": 2,
            "delay_sec": 1.2,
            "points": [{"pos_x": 8.5, "pos_y": 6.5, "is_elite": True}],
        })
        decoded_wave = self.round_trip(wave_env)
        self.assertEqual(decoded_wave.wave_warning.wave_index, 2)
        self.assertTrue(decoded_wave.wave_warning.points[0].is_elite)

        combo_env = self.message("Envelope", msg_id=78, combo_event={
            "kind": 1,
            "pos_x": 10.0,
            "pos_y": 5.0,
            "radius": 3.5,
            "actor_id": 1,
            "target_id": 2,
        })
        decoded_combo = self.round_trip(combo_env)
        self.assertEqual(decoded_combo.combo_event.kind, 1)
        self.assertAlmostEqual(decoded_combo.combo_event.radius, 3.5)

        beam_env = self.message("Envelope", msg_id=79, beam_event={
            "attacker_id": 1,
            "weapon_id": 16,
            "start_x": 2.0,
            "start_y": 3.0,
            "end_x": 18.0,
            "end_y": 3.0,
            "enhance_flags": 5,
            "hit_count": 2,
        })
        decoded_beam = self.round_trip(beam_env)
        self.assertEqual(decoded_beam.beam_event.weapon_id, 16)
        self.assertEqual(decoded_beam.beam_event.hit_count, 2)

        telegraph_env = self.message("Envelope", msg_id=80, telegraph_event={
            "source_entity_id": 42,
            "kind": 3,
            "start_x": 6.0,
            "start_y": 5.0,
            "end_x": 12.0,
            "end_y": 8.0,
            "radius_or_width": 2.0,
            "duration_sec": 0.7,
        })
        decoded_tg = self.round_trip(telegraph_env)
        self.assertEqual(decoded_tg.telegraph_event.source_entity_id, 42)
        self.assertEqual(decoded_tg.telegraph_event.kind, 3)
        self.assertAlmostEqual(decoded_tg.telegraph_event.end_x, 12.0)

        offer_env = self.message("Envelope", msg_id=81, talent_offer={
            "stage_major": 1,
            "stage_minor": 5,
            "next_major": 2,
            "next_minor": 1,
            "option_ids": [2, 8, 12],
            "timeout_sec": 15.0,
            "total_voters": 2,
            "offer_seq": 3,
        })
        decoded_offer = self.round_trip(offer_env)
        self.assertEqual(list(decoded_offer.talent_offer.option_ids), [2, 8, 12])
        self.assertEqual(decoded_offer.talent_offer.offer_seq, 3)

        select_env = self.message("Envelope", msg_id=82, talent_select={
            "offer_seq": 3,
            "talent_id": 8,
        })
        decoded_select = self.round_trip(select_env)
        self.assertEqual(decoded_select.talent_select.talent_id, 8)

        progress_env = self.message("Envelope", msg_id=83, talent_progress={
            "offer_seq": 3,
            "selected_count": 1,
            "total_voters": 2,
            "remaining_sec": 11.5,
            "choices": [{"uid": 10001, "talent_id": 8}, {"uid": 10002, "talent_id": 0}],
        })
        decoded_prog = self.round_trip(progress_env)
        self.assertEqual(decoded_prog.talent_progress.selected_count, 1)
        self.assertEqual(len(decoded_prog.talent_progress.choices), 2)

    def test_protocol_version_is_synchronized(self):
        proto = (ROOT / "Knight-Proto/knight.proto").read_text(encoding="utf-8")
        doc = (ROOT / "Docs/protocol.md").read_text(encoding="utf-8")
        expected = str(PROTO_VERSION)
        self.assertEqual(re.search(r"PROTO_VERSION = (\d+)", proto).group(1), expected)
        self.assertRegex(doc, rf"\| `proto_version` \| {expected} \|")
        self.assertIn(f"`proto_version = {expected}`", doc)


if __name__ == "__main__":
    unittest.main(verbosity=2)
