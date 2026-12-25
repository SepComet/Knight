<script setup lang="ts">
import { ref, watch } from 'vue'
import { Clock, FlaskConical, Hash, Skull, Swords, Trophy } from 'lucide-vue-next'
import { getMatchDetail } from '@/api/endpoints'
import type { MatchDetailResponse } from '@/types/admin'
import { getBossName, getBossSprite, getCharacterMeta, getWeaponMeta } from '@/constants/gameMeta'
import {
  formatDateTime,
  formatDuration,
  formatNumber,
  isVictoryOutcome,
} from '@/utils/format'
import SlideDrawer from '@/components/common/SlideDrawer.vue'
import PixelSprite from '@/components/common/PixelSprite.vue'
import StateBanner from '@/components/common/StateBanner.vue'

const props = defineProps<{
  matchId: string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'inspect-seed', seed: string): void
}>()

const loading = ref(false)
const errorMsg = ref('')
const detail = ref<MatchDetailResponse | null>(null)

async function load(matchId: string) {
  loading.value = true
  errorMsg.value = ''
  try {
    detail.value = await getMatchDetail(matchId)
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : '加载对局详情失败'
  } finally {
    loading.value = false
  }
}

watch(
  () => props.matchId,
  (id) => {
    if (id) load(id)
    else detail.value = null
  },
  { immediate: true },
)
</script>

<template>
  <SlideDrawer
    :open="Boolean(matchId)"
    :title="detail ? `对局明细 #${detail.match.match_id}` : '历史对局明细'"
    :subtitle="detail ? `Seed: ${detail.match.seed}` : ''"
    width-class="max-w-3xl"
    @close="emit('close')"
  >
    <StateBanner v-if="loading && !detail" mode="loading" />
    <StateBanner
      v-else-if="errorMsg && !detail"
      mode="error"
      :title="errorMsg"
      @retry="matchId && load(matchId)"
    />

    <div v-else-if="detail" class="space-y-5">
      <!-- Match Meta Summary -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <div class="ops-card p-3 bg-obsidian/70">
          <div class="text-[11px] text-slate-500 flex items-center gap-1">
            <Trophy class="w-3.5 h-3.5 text-gold" />
            <span>胜负结果</span>
          </div>
          <div class="mt-1.5">
            <span
              class="px-2 py-0.5 rounded text-xs font-semibold border"
              :class="
                isVictoryOutcome(detail.match.outcome)
                  ? 'text-healthy bg-healthy/15 border-healthy/40'
                  : 'text-hp bg-hp/15 border-hp/40'
              "
            >
              {{ isVictoryOutcome(detail.match.outcome) ? 'Victory 通关' : 'Defeat 团灭' }}
            </span>
          </div>
        </div>

        <div class="ops-card p-3 bg-obsidian/70">
          <div class="text-[11px] text-slate-500 flex items-center gap-1">
            <Swords class="w-3.5 h-3.5 text-shield" />
            <span>到达关卡</span>
          </div>
          <div class="text-base font-bold font-mono tabular-nums text-slate-100 mt-1">
            {{ detail.match.reached_stage || '—' }}
            <span class="text-xs font-normal text-slate-400">
              ({{ detail.match.rooms_cleared ?? 0 }} 房)
            </span>
          </div>
        </div>

        <div class="ops-card p-3 bg-obsidian/70">
          <div class="text-[11px] text-slate-500 flex items-center gap-1">
            <Skull class="w-3.5 h-3.5 text-hp" />
            <span>遭遇 Boss</span>
          </div>
          <div class="text-sm font-semibold text-slate-100 mt-1.5 flex items-center gap-2">
            <PixelSprite
              v-if="getBossSprite(detail.match.boss_id)"
              :src="getBossSprite(detail.match.boss_id)!"
              :alt="detail.match.boss_name || getBossName(detail.match.boss_id)"
              :size="22"
            />
            <span>{{ detail.match.boss_name || getBossName(detail.match.boss_id) }}</span>
          </div>
        </div>

        <div class="ops-card p-3 bg-obsidian/70">
          <div class="text-[11px] text-slate-500 flex items-center gap-1">
            <Clock class="w-3.5 h-3.5 text-energy" />
            <span>对局耗时</span>
          </div>
          <div class="text-base font-bold font-mono tabular-nums text-energy mt-1">
            {{ formatDuration(detail.match.duration_sec) }}
          </div>
        </div>
      </div>

      <div class="ops-card px-4 py-2.5 bg-obsidian/60 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400 font-mono tabular-nums">
        <div class="flex items-center gap-2.5">
          <span class="flex items-center gap-1.5">
            <Hash class="w-3.5 h-3.5 text-gold" />
            Seed: <strong class="text-slate-200">{{ detail.match.seed }}</strong>
          </span>
          <button
            v-if="detail.match.seed"
            type="button"
            class="ops-btn-ghost px-2 py-0.5 text-[11px] font-sans text-energy hover:text-gold"
            @click="emit('inspect-seed', detail.match.seed)"
          >
            <FlaskConical class="w-3 h-3" />
            复现 Seed 拓扑
          </button>
        </div>
        <span>结算时间：{{ formatDateTime(detail.match.finished_at || detail.match.created_at) }}</span>
      </div>

      <!-- Players Scoreboard -->
      <div class="space-y-2">
        <h3 class="text-sm font-semibold text-slate-200">
          参战玩家战绩（{{ detail.players.length }} 人）
        </h3>

        <StateBanner
          v-if="!detail.players.length"
          mode="empty"
          title="无玩家战绩明细"
          compact
        />

        <div v-else class="ops-card overflow-x-auto">
          <table class="w-full text-xs">
            <thead class="bg-obsidian/80 text-slate-400 border-b border-border">
              <tr>
                <th class="px-3 py-2 text-left font-medium">玩家</th>
                <th class="px-3 py-2 text-left font-medium">角色 / 武器</th>
                <th class="px-3 py-2 text-right font-medium">击杀</th>
                <th class="px-3 py-2 text-right font-medium">输出</th>
                <th class="px-3 py-2 text-right font-medium">承伤</th>
                <th class="px-3 py-2 text-center font-medium">状态</th>
                <th class="px-3 py-2 text-right font-medium">蓝币结算</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border/60">
              <tr
                v-for="p in detail.players"
                :key="p.uid"
                class="hover:bg-panel-elevated/60"
              >
                <td class="px-3 py-2.5">
                  <div class="font-medium text-slate-200">{{ p.nickname || p.username || '冒险者' }}</div>
                  <div class="text-[11px] font-mono tabular-nums text-slate-500">{{ p.uid }}</div>
                </td>
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-2">
                    <div class="flex items-center gap-1">
                      <PixelSprite
                        :src="getCharacterMeta(p.character_id).sprite"
                        :alt="getCharacterMeta(p.character_id).displayName"
                        :size="20"
                      />
                      <span class="text-slate-300">{{ getCharacterMeta(p.character_id).displayName }}</span>
                    </div>
                    <span class="text-slate-600">/</span>
                    <div class="flex items-center gap-1">
                      <PixelSprite
                        :src="getWeaponMeta(p.weapon_id).sprite"
                        :alt="getWeaponMeta(p.weapon_id).displayName"
                        :size="18"
                      />
                      <span class="text-slate-400">{{ getWeaponMeta(p.weapon_id).displayName }}</span>
                    </div>
                  </div>
                </td>
                <td class="px-3 py-2.5 text-right font-mono tabular-nums text-slate-100 font-semibold">
                  {{ p.kills }}
                </td>
                <td class="px-3 py-2.5 text-right font-mono tabular-nums text-gold">
                  {{ formatNumber(p.damage_dealt) }}
                </td>
                <td class="px-3 py-2.5 text-right font-mono tabular-nums text-hp">
                  {{ formatNumber(p.damage_taken) }}
                </td>
                <td class="px-3 py-2.5 text-center">
                  <span
                    class="px-1.5 py-0.5 rounded text-[11px] border"
                    :class="
                      (p.alive ?? p.survived ?? false)
                        ? 'text-healthy bg-healthy/15 border-healthy/30'
                        : 'text-hp bg-hp/15 border-hp/30'
                    "
                  >
                    {{ (p.alive ?? p.survived ?? false) ? '存活' : '阵亡' }}
                  </span>
                </td>
                <td class="px-3 py-2.5 text-right font-mono tabular-nums font-semibold">
                  <span v-if="p.coins_earned !== undefined && p.coins_earned !== null" class="text-purple-300">
                    +{{ formatNumber(p.coins_earned) }}
                  </span>
                  <span v-else class="text-slate-600 font-normal">—</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </SlideDrawer>
</template>
