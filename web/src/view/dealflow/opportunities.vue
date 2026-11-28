<template>
  <section aria-label="商机管道" class="mt-6">
    <h3 class="mb-3 font-semibold">商机管道</h3>
    <p>赢单仅记录结果，不自动生成合同、销售额或回款。</p>
    <form aria-label="商机筛选" class="my-3 flex flex-wrap items-center gap-3" @submit.prevent="search.page = 1; load()">
      <label for="op-keyword">商机名称筛选</label><el-input id="op-keyword" v-model="search.keyword" maxlength="128" class="max-w-xs" />
      <label for="op-stage">阶段筛选</label><select id="op-stage" v-model="search.stage" class="rounded border p-2"><option value="">全部</option><option v-for="(name, key) in stages" :key="key" :value="key">{{ name }}</option></select>
      <el-button native-type="submit" :disabled="saving">查询商机</el-button>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
    <el-table :data="result.list" row-key="id" v-loading="loading" empty-text="当前筛选下暂无商机">
      <el-table-column label="商机名称" prop="name" min-width="150" />
      <el-table-column label="预计金额（CNY元）" min-width="160"><template #default="{ row }">{{ formatOpportunityMoney(row.amountCents) }}</template></el-table-column>
      <el-table-column label="预计关闭日" prop="expectedCloseDate" min-width="130" />
      <el-table-column label="阶段"><template #default="{ row }">{{ label(row.stage) }}</template></el-table-column>
      <el-table-column label="结果原因" prop="reason" min-width="130" />
      <el-table-column label="操作" min-width="210"><template #default="{ row }">
        <el-button :disabled="saving" @click="showHistory(row)">阶段历史</el-button>
        <el-button v-if="canUpdate && row.availableStages.length" :disabled="saving" @click="selectTransition(row)">变更阶段</el-button>
      </template></el-table-column>
    </el-table>
    <el-pagination class="my-3" layout="total, prev, pager, next" :total="result.total" :page-size="search.pageSize" :current-page="search.page" @current-change="pageChanged" />
    <form v-if="canUpdate" aria-label="新增商机" class="my-4 grid max-w-xl gap-2" @submit.prevent="create">
      <label for="op-name">商机名称</label><el-input id="op-name" v-model="draft.name" maxlength="128" required />
      <label for="op-money">预计金额（元）</label><el-input id="op-money" v-model="draft.money" maxlength="13" inputmode="decimal" required placeholder="例如 123.45" />
      <label for="op-date">预计关闭日</label><input id="op-date" v-model="draft.date" type="date" min="1000-01-01" max="9999-12-31" required class="rounded border p-2" />
      <el-button native-type="submit" type="primary" :loading="saving">创建商机</el-button>
    </form>
    <form v-if="selected && canUpdate" aria-label="商机阶段变更" class="my-4 grid max-w-xl gap-2" @submit.prevent="transition">
      <h4>变更 {{ selected.name }} 的阶段（当前：{{ label(selected.stage) }}）</h4>
      <label for="op-next-stage">目标阶段</label><select id="op-next-stage" v-model="change.stage" required class="rounded border p-2"><option value="" disabled>请选择</option><option v-for="stage in selected.availableStages" :key="stage" :value="stage">{{ label(stage) }}</option></select>
      <label for="op-reason">变更原因（赢单/输单必填）</label><el-input id="op-reason" v-model="change.reason" type="textarea" maxlength="512" :required="['won', 'lost'].includes(change.stage)" />
      <div><el-button native-type="submit" type="primary" :loading="saving">保存阶段</el-button><el-button :disabled="saving" @click="selected = undefined">取消</el-button></div>
    </form>
    <div v-if="historyName" aria-label="商机阶段历史" class="my-4">
      <h4 class="font-semibold">{{ historyName }} · 阶段历史</h4>
      <ol><li v-for="item in history" :key="item.id" class="my-2 whitespace-pre-wrap">版本 {{ item.version }} · {{ item.actorName }} · {{ new Date(item.createdAt).toLocaleString() }} · {{ item.fromStage ? label(item.fromStage) : '创建' }} → {{ label(item.toStage) }}<p v-if="item.reason">{{ item.reason }}</p></li></ol>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { createOpportunity, listOpportunities, transitionOpportunity, getOpportunityHistory, type Opportunity, type OpportunityPage, type OpportunityHistory } from '@/api/dealflow-crm'
import { parseOpportunityMoney, formatOpportunityMoney } from '@/utils/dealflow-money'
import { useDealflowSession } from '@/pinia/modules/dealflow-session'
const props = defineProps<{ tenantId: string; customerId: string; canUpdate: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const stages: Record<string, string> = { qualified: '已确认', proposal: '方案沟通', negotiation: '商务洽谈', won: '赢单', lost: '输单' }
const label = (value: string) => stages[value] || value
const search = reactive({ page: 1, pageSize: 10, stage: '', keyword: '' })
const draft = reactive({ name: '', money: '', date: '' }), change = reactive({ stage: '', reason: '' })
const result = ref<OpportunityPage>({ list: [], total: 0, page: 1, pageSize: 10 })
const selected = ref<Opportunity>(), history = ref<OpportunityHistory[]>([]), historyName = ref('')
const loading = ref(false), saving = ref(false), error = ref('')
const session = useDealflowSession(), lifetime = new AbortController()
let reading: AbortController | undefined
function abort() { lifetime.abort(); reading?.abort() }
watch(() => session.menu, abort, { flush: 'sync' })
onBeforeUnmount(abort)
onMounted(load)
async function load() {
  if (lifetime.signal.aborted) return
  reading?.abort(); const request = new AbortController(); reading = request
  loading.value = true; error.value = ''; result.value = { list: [], total: 0, page: search.page, pageSize: search.pageSize }
  historySequence++
  selected.value = undefined; history.value = []; historyName.value = ''
  try {
    const page = await listOpportunities(props.tenantId, props.customerId, { ...search }, request.signal)
    if (!request.signal.aborted && !lifetime.signal.aborted) result.value = page
  } catch { if (!request.signal.aborted && !lifetime.signal.aborted) error.value = '商机加载失败，请刷新客户并核对当前权限。' }
  finally { if (!request.signal.aborted && !lifetime.signal.aborted) loading.value = false }
}
function pageChanged(page: number) { search.page = page; void load() }
function selectTransition(row: Opportunity) { selected.value = row; change.stage = ''; change.reason = '' }
async function mutate(action: () => Promise<unknown>) {
  if (saving.value || lifetime.signal.aborted) return
  saving.value = true; error.value = ''
  try { await action(); if (!lifetime.signal.aborted) { await load(); emit('changed') } }
  catch { if (!lifetime.signal.aborted) error.value = '未能保存。请核对输入；若版本或权限变化，请刷新后重试。' }
  finally { if (!lifetime.signal.aborted) saving.value = false }
}
async function create() {
  if (!props.canUpdate) return
  let amountCents: string
  try { amountCents = parseOpportunityMoney(draft.money) }
  catch (e) { error.value = e instanceof Error ? e.message : '金额无效'; return }
  await mutate(async () => { await createOpportunity(props.tenantId, props.customerId, { name: draft.name, amountCents, expectedCloseDate: draft.date }, lifetime.signal); draft.name = ''; draft.money = ''; draft.date = ''; search.page = 1; search.stage = ''; search.keyword = '' })
}
async function transition() {
  const row = selected.value
  if (!props.canUpdate || !row || !change.stage) return
  await mutate(() => transitionOpportunity(props.tenantId, props.customerId, row.id, { stage: change.stage, reason: change.reason, expectedVersion: row.version }, lifetime.signal))
}
let historySequence = 0
async function showHistory(row: Opportunity) {
  const sequence = ++historySequence
  history.value = []; historyName.value = ''
  try { const items = await getOpportunityHistory(props.tenantId, props.customerId, row.id, lifetime.signal); if (!lifetime.signal.aborted && sequence === historySequence) { history.value = items; historyName.value = row.name } }
  catch { if (!lifetime.signal.aborted && sequence === historySequence) error.value = '阶段历史加载失败。' }
}
</script>
