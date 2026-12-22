<template>
  <div>
    <AdminSplitLayout>
      <template #content>
        <LoadingOverlay :loading="isLoading && !channels.length" reserve-height>
          <div class="space-y-6">
            <Card v-for="channel in channels" :key="channel.channel">
              <CardHeader class="flex flex-row items-center justify-between space-y-0">
                <div>
                  <CardTitle>{{ channel.label }}</CardTitle>
                  <CardDescription v-if="channel.error" class="text-destructive">
                    {{ t('admin.channelAccounts.unavailable') }}: {{ channel.error }}
                  </CardDescription>
                  <!-- omnichannel: Fanpage Web, Pages picked from a Facebook login on an agent (D18) -->
                  <CardDescription v-else-if="channel.web_bridge">
                    {{ t('admin.channelAccounts.webBridgeHint') }}
                  </CardDescription>
                  <!-- omnichannel: SMS, per-branch installer zip (gateway /gw/accounts/sms/{name}/installer) -->
                  <CardDescription v-else-if="channel.channel === 'sms'">
                    {{ t('admin.channelAccounts.smsInstallerHelp') }}
                  </CardDescription>
                </div>
                <div v-if="channel.web_bridge" class="flex gap-2">
                  <Button size="sm" variant="outline" :disabled="!!channel.error" @click="openPages('')">
                    {{ t('admin.channelAccounts.fbweb.choosePages') }}
                  </Button>
                  <Button
                    v-if="channel.browser_login"
                    size="sm"
                    :disabled="!!channel.error"
                    @click="openLogin(channel, null)"
                  >
                    {{ t('admin.channelAccounts.fbweb.signIn') }}
                  </Button>
                </div>
                <Button
                  v-else
                  size="sm"
                  :disabled="!!channel.error"
                  @click="openLogin(channel, null)"
                >
                  {{ t('admin.channelAccounts.add') }}
                </Button>
              </CardHeader>
              <CardContent>
                <p v-if="!channel.accounts.length" class="text-sm text-muted-foreground">
                  {{ t('admin.channelAccounts.empty') }}
                </p>
                <ul class="divide-y">
                  <li
                    v-for="account in channel.accounts"
                    :key="account.name"
                    class="flex flex-wrap items-center gap-3 py-3"
                  >
                    <Avatar class="size-9">
                      <AvatarImage
                        v-if="account.profile?.avatar"
                        :src="account.profile.avatar"
                        referrerpolicy="no-referrer"
                      />
                      <AvatarFallback>{{ displayName(account).slice(0, 2).toUpperCase() }}</AvatarFallback>
                    </Avatar>
                    <div class="min-w-0 flex-1">
                      <div class="font-medium truncate">{{ displayName(account) }}</div>
                      <div class="text-xs text-muted-foreground truncate">
                        {{ channel.label }} - {{ account.name }}
                        <span v-if="account.profile?.uid"> · {{ account.profile.uid }}</span>
                      </div>
                      <!-- omnichannel: Facebook leaving by a branch's reception computer (D45) -->
                      <div
                        v-if="egressStatus(account) !== 'none'"
                        class="text-xs mt-0.5"
                        :class="egressStatus(account) === 'offline' ? 'text-orange-600' : 'text-muted-foreground'"
                      >
                        {{ egressStatus(account) === 'offline'
                          ? t('admin.channelAccounts.egressOffline', { branch: egressBranch(account) })
                          : t('admin.channelAccounts.egressVia', { branch: egressBranch(account) }) }}
                      </div>
                      <div
                        v-if="accountReason(account)"
                        class="text-xs mt-0.5"
                        :class="needsSignIn(account) ? 'text-destructive' : 'text-muted-foreground'"
                      >
                        {{ accountReason(account) }}
                      </div>
                    </div>
                    <!-- omnichannel: agents may call this account's customers (gateway settings, off by default) -->
                    <!-- SMS: điện thoại chi nhánh quay số khi nhân viên bấm 📞 (gateway calls.sms_accounts) -->
                    <label
                      v-if="channel.channel === 'sms' && callSettings.smsAvailable"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                    >
                      <Switch
                        :checked="callSettings.smsAccounts.includes(account.name)"
                        :disabled="busy === 'call/' + account.name"
                        @update:checked="(on) => setCalls(account.name, on, false, 'sms')"
                      />
                      {{ t('admin.channelAccounts.calls') }}
                    </label>
                    <!-- Fanpage Web: khách gọi Trang qua Messenger đổ chuông ở Libredesk (gateway calls.fbweb_accounts) -->
                    <label
                      v-if="channel.channel === 'fb-bridge-web' && callSettings.fbwebAvailable"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                      :title="t('admin.channelAccounts.fbwebCallsHint')"
                    >
                      <Switch
                        :checked="callSettings.fbwebAccounts.includes(account.name)"
                        :disabled="busy === 'call/' + account.name"
                        @update:checked="(on) => setCalls(account.name, on, false, 'fb-bridge-web')"
                      />
                      {{ t('admin.channelAccounts.calls') }}
                    </label>
                    <label
                      v-if="channel.channel === 'zalo' && callSettings.available"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                    >
                      <Switch
                        :checked="callSettings.accounts.includes(account.name)"
                        :disabled="busy === 'call/' + account.name"
                        @update:checked="(on) => setCalls(account.name, on)"
                      />
                      {{ t('admin.channelAccounts.calls') }}
                    </label>
                    <label
                      v-if="channel.channel === 'zalo' && callSettings.available"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                    >
                      <Switch
                        :checked="callSettings.videoAccounts.includes(account.name)"
                        :disabled="busy === 'call/' + account.name"
                        @update:checked="(on) => setCalls(account.name, on, true)"
                      />
                      {{ t('admin.channelAccounts.videoCalls') }}
                    </label>
                    <!-- omnichannel: Facebook account leaves by a branch's reception computer (gateway /gw/fb-egress, omi only) -->
                    <label
                      v-if="channel.channel === 'facebook' && egressView.available"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                      :title="t('admin.channelAccounts.egressHint', { max: egressView.max_per_branch || 4 })"
                    >
                      {{ t('admin.channelAccounts.egress') }}
                      <select
                        class="h-8 max-w-48 rounded-md border border-input bg-background px-2 text-xs"
                        :value="egressBranch(account)"
                        :disabled="busy === 'egress/' + account.name"
                        @change="(e) => saveEgress(account, e.target.value, e.target)"
                      >
                        <option value="">{{ t('admin.channelAccounts.egressDirect') }}</option>
                        <option
                          v-for="b in egressOptions(egressView, egressBranch(account))"
                          :key="b.name"
                          :value="b.name"
                          :disabled="b.full"
                        >
                          {{ b.name }} ({{ b.used }}/{{ b.max }}){{ b.online ? '' : ' - ' + t('admin.channelAccounts.egressBranchOff') }}
                        </option>
                      </select>
                    </label>
                    <!-- omnichannel: branch code of the account (gateway settings "branches"; hidden on older gateways) -->
                    <label
                      v-if="branchSettings.available"
                      class="flex items-center gap-2 text-xs text-muted-foreground"
                      :title="t('admin.channelAccounts.branchHint')"
                    >
                      {{ t('admin.channelAccounts.branch') }}
                      <Input
                        :model-value="branchDraft(channel, account)"
                        class="h-8 w-28 text-xs"
                        placeholder="B1"
                        autocomplete="off"
                        :disabled="busy === 'branch/' + key(channel, account.name)"
                        @update:model-value="(value) => (branchDrafts[key(channel, account.name)] = value)"
                        @keydown.enter="$event.target.blur()"
                        @blur="saveBranch(channel, account)"
                      />
                    </label>
                    <Badge :variant="accountStatus(account).variant">
                      {{ t(accountStatus(account).key) }}
                    </Badge>
                    <div class="flex gap-2">
                      <Button
                        v-if="!channel.web_bridge || (channel.browser_login && account.profile?.login)"
                        size="sm"
                        :variant="needsSignIn(account) ? 'default' : 'outline'"
                        @click="openLogin(channel, channel.web_bridge ? account.profile.login : account.name)"
                      >
                        {{ t('admin.channelAccounts.relogin') }}
                      </Button>
                      <Button
                        v-if="!needsSignIn(account)"
                        size="sm"
                        variant="outline"
                        :disabled="busy === key(channel, account.name)"
                        @click="reconnect(channel, account.name)"
                      >
                        {{ t('admin.channelAccounts.reconnect') }}
                      </Button>
                      <Button
                        v-if="channel.channel === 'sms'"
                        size="sm"
                        variant="outline"
                        :disabled="installing.busy"
                        @click="askInstaller(account.name)"
                      >
                        {{ t('admin.channelAccounts.smsInstaller') }}
                      </Button>
                      <Button
                        v-if="account.state === 'running' && !channel.token_login && !channel.oauth_login && !channel.web_bridge"
                        size="sm"
                        variant="outline"
                        @click="openCompose(channel, account)"
                      >
                        {{ t('admin.channelAccounts.newMessage') }}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        class="text-destructive"
                        @click="askRemove(channel, account.name)"
                      >
                        {{ t('admin.channelAccounts.remove') }}
                      </Button>
                    </div>
                    <!-- omnichannel: why and when the account dropped, as reported by the bot -->
                    <details v-if="account.history?.length" class="basis-full pl-12 text-xs">
                      <summary class="cursor-pointer text-muted-foreground select-none">
                        {{ t('admin.channelAccounts.history', { count: account.history.length }) }}
                      </summary>
                      <ul class="mt-2 space-y-1">
                        <li v-for="(entry, i) in historyEntries(account, locale)" :key="i" class="flex gap-2">
                          <span class="w-24 shrink-0 tabular-nums text-muted-foreground">{{ entry.at }}</span>
                          <span>{{ entry.icon }}</span>
                          <span :class="entry.tone">
                            {{ entry.message }}
                            <span v-if="entry.count" class="text-muted-foreground">
                              ({{ t('admin.channelAccounts.historyRepeat', { count: entry.count, at: entry.lastAt }) }})
                            </span>
                          </span>
                        </li>
                      </ul>
                    </details>
                  </li>
                </ul>
              </CardContent>
            </Card>
          </div>
        </LoadingOverlay>

        <Dialog :open="!!login" @update:open="(open) => !open && closeLogin()">
          <DialogContent :class="login?.channel.browser_login ? 'sm:max-w-[960px]' : 'sm:max-w-[440px]'">
            <DialogHeader>
              <DialogTitle>
                {{ login?.channel.label }}
                <span v-if="login?.locked">- {{ login?.name }}</span>
              </DialogTitle>
              <DialogDescription>
                {{
                  t(
                    login?.channel.qr_login
                      ? 'admin.channelAccounts.scanQr'
                      : login?.channel.agent_link
                        ? 'admin.channelAccounts.smsHint'
                        : login?.channel.token_login
                        ? 'admin.channelAccounts.fanpageHint'
                        : login?.channel.oauth_login
                          ? 'admin.channelAccounts.zaloOAHint'
                          : login?.channel.web_bridge
                            ? 'admin.channelAccounts.fbweb.loginHint'
                            : 'admin.channelAccounts.facebookHint'
                  )
                }}
              </DialogDescription>
            </DialogHeader>

            <div v-if="login && !login.locked" class="space-y-2">
              <label class="text-sm font-medium">
                {{ t(login.channel.web_bridge ? 'admin.channelAccounts.fbweb.loginName' : 'admin.channelAccounts.accountName') }}
              </label>
              <div class="flex gap-2">
                <Input v-model="login.name" :placeholder="login.channel.web_bridge ? 'owner' : 'shop1'" @keydown.enter="lockName" />
                <Button @click="lockName">{{ t('admin.channelAccounts.start') }}</Button>
              </div>
              <p class="text-xs text-muted-foreground">
                {{ t(login.channel.web_bridge ? 'admin.channelAccounts.fbweb.loginNameHint' : 'admin.channelAccounts.accountNameHint') }}
              </p>
            </div>

            <template v-else-if="login">
              <!-- Zalo: QR -->
              <div v-if="login.channel.qr_login" class="flex flex-col items-center gap-3">
                <img
                  v-if="login.status?.qr"
                  :src="login.status.qr"
                  alt="QR"
                  class="size-64 rounded-md border bg-white p-2 [image-rendering:pixelated]"
                />
                <Spinner v-else-if="!finished" />
                <p class="text-sm text-center">{{ login.status?.message || t('admin.channelAccounts.scanQr') }}</p>
              </div>

              <!-- SMS: link code for the branch's Vetgo Phone Desktop (agent over Tailscale) -->
              <div v-else-if="login.channel.agent_link" class="space-y-3">
                <template v-if="login.link">
                  <p class="text-sm">{{ t('admin.channelAccounts.smsLinkReady') }}</p>
                  <div v-if="login.link.url" class="space-y-1">
                    <label class="text-xs text-muted-foreground">{{ t('admin.channelAccounts.smsLinkUrl') }}</label>
                    <Input :model-value="login.link.url" readonly class="font-mono text-xs" @focus="$event.target.select()" />
                  </div>
                  <div class="space-y-1">
                    <label class="text-xs text-muted-foreground">{{ t('admin.channelAccounts.smsLinkCode') }}</label>
                    <div class="flex gap-2">
                      <Input :model-value="login.link.code" readonly class="font-mono text-xs" @focus="$event.target.select()" />
                      <Button size="sm" variant="outline" @click="copyText(login.link.code)">{{ t('admin.channelAccounts.copy') }}</Button>
                    </div>
                  </div>
                  <p class="text-xs text-destructive">{{ t('admin.channelAccounts.smsLinkOnce') }}</p>
                </template>
                <p v-else-if="login.status?.message" class="text-sm" :class="{ 'text-destructive': login.status.status === 'error' }">
                  {{ login.status.message }}
                </p>
                <div v-if="!login.link" class="flex flex-wrap justify-end gap-2">
                  <Button
                    v-if="login.channel.channel === 'sms'"
                    variant="outline"
                    :disabled="login.started || installing.busy"
                    @click="askInstaller(login.name)"
                  >
                    {{ t('admin.channelAccounts.smsInstaller') }}
                  </Button>
                  <Button :disabled="login.started" @click="createLinkCode">
                    {{ t('admin.channelAccounts.smsCreateLink') }}
                  </Button>
                </div>
              </div>

              <!-- Fanpage: page access token (Messenger Platform) -->
              <div v-else-if="login.channel.token_login" class="space-y-2">
                <Textarea
                  id="fanpage-token"
                  v-model="login.token"
                  rows="4"
                  class="font-mono text-xs"
                  :placeholder="t('admin.channelAccounts.pageToken')"
                />
                <p v-if="login.status?.message" class="text-sm" :class="{ 'text-destructive': login.status.status === 'error' }">
                  {{ login.status.message }}
                </p>
                <div class="flex justify-end">
                  <Button :disabled="login.started || !(login.token || '').trim()" @click="connectToken">
                    {{ t('admin.channelAccounts.connectPage') }}
                  </Button>
                </div>
              </div>

              <!-- Zalo OA: the OA admin grants access on Zalo's page (OAuth) -->
              <div v-else-if="login.channel.oauth_login" class="space-y-2">
                <div v-if="login.status?.message" class="flex items-center gap-2 text-sm">
                  <Spinner v-if="login.status.status === 'running'" class="size-4" />
                  <span :class="{ 'text-destructive': login.status.status === 'error' }">{{ login.status.message }}</span>
                </div>
                <div class="flex justify-end">
                  <Button :disabled="login.started" @click="connectOAuth">
                    {{ t('admin.channelAccounts.connectOA') }}
                  </Button>
                </div>
              </div>

              <!-- Facebook: embedded browser (noVNC) -->
              <div v-else class="space-y-2">
                <div class="flex items-center gap-2 text-sm">
                  <Spinner v-if="login.started && !finished && !login.status?.vnc" class="size-4" />
                  <span>{{ login.status?.message }}</span>
                </div>
                <iframe
                  v-if="login.status?.vnc && !finished"
                  :src="login.status.vnc"
                  class="w-full aspect-[16/10] rounded-md border bg-black"
                  referrerpolicy="no-referrer"
                />
                <div class="flex gap-2">
                  <Button v-if="!login.started || (finished && login.status?.status !== 'success')" @click="startLogin">
                    {{ t('admin.channelAccounts.start') }}
                  </Button>
                  <Button v-if="login.started && !finished" variant="outline" size="sm" @click="cancelLogin">
                    {{ t('admin.channelAccounts.cancelLogin') }}
                  </Button>
                </div>
              </div>
            </template>
          </DialogContent>
        </Dialog>

        <Dialog :open="!!compose" @update:open="(open) => !open && (compose = null)">
          <DialogContent class="sm:max-w-[480px]">
            <DialogHeader>
              <DialogTitle>
                {{ t('admin.channelAccounts.newMessage') }} - {{ compose?.channel.label }} {{ compose?.account }}
              </DialogTitle>
              <DialogDescription>{{ t('admin.channelAccounts.newMessageHint') }}</DialogDescription>
            </DialogHeader>
            <template v-if="compose">
              <Input
                v-model="compose.to"
                :placeholder="
                  compose.channel.channel === 'zalo'
                    ? t('admin.channelAccounts.recipientZalo')
                    : t('admin.channelAccounts.recipientFacebook')
                "
              />
              <Textarea v-model="compose.text" rows="4" :placeholder="t('admin.channelAccounts.firstMessage')" />
              <p v-if="compose.error" class="text-sm text-destructive">{{ compose.error }}</p>
              <div class="flex justify-end">
                <Button :disabled="compose.sending || !compose.to.trim() || !compose.text.trim()" @click="sendFirstMessage">
                  {{ t('admin.channelAccounts.sendFirst') }}
                </Button>
              </div>
            </template>
          </DialogContent>
        </Dialog>

        <FanpageWebPages
          :open="pages.open"
          :wait-for="pages.waitFor"
          :reload="pages.reload"
          @close="pages.open = false"
          @changed="loadAccounts"
          @toast="toast"
          @relogin="(name) => openLogin(fbwebChannel(), name)"
          @remove="(name) => askRemove(fbwebChannel(), name)"
        />

        <!-- omnichannel: SMS installer download makes a new link code, so confirm first -->
        <AlertDialog :open="!!installing.name" @update:open="(open) => !open && !installing.busy && (installing.name = '')">
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>{{ t('admin.channelAccounts.smsInstallerTitle', { name: installing.name }) }}</AlertDialogTitle>
              <AlertDialogDescription class="space-y-2">
                <span class="block">{{ t('admin.channelAccounts.smsInstallerConfirm') }}</span>
                <span class="block font-medium text-destructive">{{ t('admin.channelAccounts.smsInstallerSecret') }}</span>
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel :disabled="installing.busy">{{ t('globals.messages.cancel') }}</AlertDialogCancel>
              <Button :disabled="installing.busy" @click="downloadInstaller">
                <Spinner v-if="installing.busy" class="mr-2 h-4 w-4" />
                {{ t('admin.channelAccounts.smsInstallerDownload') }}
              </Button>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>

        <AlertDialog :open="!!removing" @update:open="(open) => !open && !purging && (removing = null)">
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>{{ t('admin.channelAccounts.remove') }}</AlertDialogTitle>
              <AlertDialogDescription>
                {{
                  t(removing?.channel.web_bridge ? 'admin.channelAccounts.fbweb.removeConfirm' : 'admin.channelAccounts.removeConfirm', {
                    name: removing ? `${removing.channel.label} - ${removing.name}` : ''
                  })
                }}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <!-- omnichannel: delete for good, conversations and files included (gateway purge.go) -->
            <div class="space-y-2 rounded-md border border-destructive/40 p-3 text-sm">
              <p class="font-medium text-destructive">{{ t('admin.channelAccounts.purge.title') }}</p>
              <p class="text-muted-foreground">{{ t('admin.channelAccounts.purge.help') }}</p>
              <Input
                v-model="purgeConfirm"
                :placeholder="t('admin.channelAccounts.purge.typeName', { name: removing?.name || '' })"
                :disabled="purging"
                autocomplete="off"
              />
            </div>
            <AlertDialogFooter>
              <AlertDialogCancel :disabled="purging">{{ t('globals.messages.cancel') }}</AlertDialogCancel>
              <Button
                variant="destructive"
                :disabled="purging || purgeConfirm.trim() !== removing?.name"
                @click="confirmPurge"
              >
                <Spinner v-if="purging" class="mr-2 h-4 w-4" />
                {{ t('admin.channelAccounts.purge.action') }}
              </Button>
              <AlertDialogAction :disabled="purging" @click="confirmRemove">{{ t('admin.channelAccounts.remove') }}</AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </template>

      <template #help>
        <p>{{ t('admin.channelAccounts.help') }}</p>
      </template>
    </AdminSplitLayout>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AdminSplitLayout from '@/layouts/admin/AdminSplitLayout.vue'
import LoadingOverlay from '@main/components/layout/LoadingOverlay.vue'
import FanpageWebPages from './FanpageWebPages.vue'
import { Button } from '@shared-ui/components/ui/button/index.js'
import { Badge } from '@shared-ui/components/ui/badge/index.js'
import { Switch } from '@shared-ui/components/ui/switch'
import { Input } from '@shared-ui/components/ui/input/index.js'
import { Textarea } from '@shared-ui/components/ui/textarea/index.js'
import { Spinner } from '@shared-ui/components/ui/spinner/index.js'
import { Avatar, AvatarFallback, AvatarImage } from '@shared-ui/components/ui/avatar/index.js'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@shared-ui/components/ui/card/index.js'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@shared-ui/components/ui/dialog/index.js'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle
} from '@shared-ui/components/ui/alert-dialog/index.js'
import { useEmitter } from '../../../composables/useEmitter.js'
import { EMITTER_EVENTS } from '../../../constants/emitterEvents.js'
import {
  accountReason,
  accountStatus,
  branchKey,
  branchSettingsFrom,
  isValidBranchId,
  noBranchSettings,
  connectedAt,
  displayName,
  egressBranch,
  egressOptions,
  egressStatus,
  errorMessage,
  fetchInstaller,
  historyEntries,
  isLoginFinished,
  isValidAccountName,
  needsSignIn,
  oauthFinished,
  saveBlob
} from '../../../features/admin/channel-accounts/channelAccounts.js'
import api from '../../../api/index.js'
import { setChannelAlerts } from '../../../features/admin/channel-accounts/useChannelAlerts.js'

const LIST_REFRESH_MS = 10000
const LOGIN_POLL_MS = 2000
const CLOSE_AFTER_SUCCESS_MS = 1500
const OAUTH_TIMEOUT_MS = 15 * 60 * 1000

const { t, locale } = useI18n()
const router = useRouter()
const emitter = useEmitter()
const isLoading = ref(false)
const channels = ref([])
const busy = ref('')
const login = ref(null) // {channel, name, locked, started, status}
const removing = ref(null)
const purgeConfirm = ref('')
const purging = ref(false)
const pages = ref({ open: false, waitFor: '', reload: 0 }) // Fanpage Web: Page chooser
let listTimer = null
let pollTimer = null

const finished = computed(() => isLoginFinished(login.value?.status?.status))
const key = (channel, name) => `${channel.channel}/${name}`

function toast (description, variant) {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, variant ? { variant, description } : { description })
}

// Gọi khách Zalo, và gọi qua điện thoại chi nhánh (SMS): tài khoản nào được bật (gateway /gw/settings/calls).
const noCallSettings = () => ({ available: false, accounts: [], videoAccounts: [], smsAvailable: false, smsAccounts: [], fbwebAvailable: false, fbwebAccounts: [] })
const callSettings = ref(noCallSettings())

async function loadCallSettings () {
  try {
    const { data } = await api.getCallSettings()
    callSettings.value = callSettingsFrom(data)
  } catch {
    callSettings.value = noCallSettings()
  }
}

function callSettingsFrom (data) {
  return {
    available: !!data.available,
    accounts: data.zalo_accounts || [],
    videoAccounts: data.video_accounts || [],
    smsAvailable: !!data.sms_available,
    smsAccounts: data.sms_accounts || [],
    fbwebAvailable: !!data.fbweb_available,
    fbwebAccounts: data.fbweb_accounts || []
  }
}

async function setCalls (name, on, video = false, channel = '') {
  busy.value = 'call/' + name
  try {
    const { data } = await api.setCallSetting(name, on, video, channel)
    callSettings.value = callSettingsFrom(data)
    const key = video ? (on ? 'videoCallsOn' : 'videoCallsOff') : (on ? 'callsOn' : 'callsOff')
    toast(t('admin.channelAccounts.' + key, { name }))
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  } finally {
    busy.value = ''
  }
}

// Facebook ra mạng qua máy lễ tân của chi nhánh SMS (gateway /gw/fb-egress, omi, D45). Gateway cũ
// (404) hay ngoài omi (available false): ẩn ô.
const egressView = ref({ available: false, max_per_branch: 4, branches: [] })

async function loadEgress () {
  try {
    const { data } = await api.getFacebookEgress()
    egressView.value = data && typeof data === 'object' ? data : { available: false, branches: [] }
  } catch {
    egressView.value = { available: false, branches: [] }
  }
}

async function saveEgress (account, branch, select) {
  const current = egressBranch(account)
  if (branch === current) return
  busy.value = 'egress/' + account.name
  try {
    const { data } = await api.setFacebookEgress(account.name, branch)
    toast(data?.message || t('admin.channelAccounts.egressSaved'))
    // Máy triển khai tạo lại container trong khoảng một phút: đọc lại sau đó.
    setTimeout(loadEgress, 60000)
  } catch (error) {
    toast(errorMessage(error), 'destructive')
    if (select) select.value = current
  } finally {
    busy.value = ''
  }
}

// Mã chi nhánh của từng tài khoản (gateway /gw/settings/branches). Gateway cũ trả 404: ẩn ô.
const branchSettings = ref(noBranchSettings())
const branchDrafts = ref({}) // key -> giá trị đang gõ, chưa lưu

async function loadBranchSettings () {
  try {
    const { data } = await api.getBranchSettings()
    branchSettings.value = branchSettingsFrom(data)
  } catch {
    branchSettings.value = noBranchSettings()
  }
}

function branchDraft (channel, account) {
  const draft = branchDrafts.value[key(channel, account.name)]
  return draft !== undefined ? draft : branchSettings.value.branches[branchKey(channel.channel, account.name)] || ''
}

async function saveBranch (channel, account) {
  const k = key(channel, account.name)
  const draft = branchDrafts.value[k]
  if (draft === undefined) return
  const branch = draft.trim()
  const current = branchSettings.value.branches[branchKey(channel.channel, account.name)] || ''
  if (branch === current) {
    delete branchDrafts.value[k]
    return
  }
  if (!isValidBranchId(branch)) {
    toast(t('admin.channelAccounts.branchInvalid'), 'destructive')
    delete branchDrafts.value[k]
    return
  }
  busy.value = 'branch/' + k
  try {
    const { data } = await api.setAccountBranch(channel.channel, account.name, branch)
    if (data && typeof data.branches === 'object') {
      branchSettings.value = branchSettingsFrom(data)
    } else {
      const branches = { ...branchSettings.value.branches }
      if (branch) branches[branchKey(channel.channel, account.name)] = branch
      else delete branches[branchKey(channel.channel, account.name)]
      branchSettings.value = { available: true, branches }
    }
    const name = displayName(account)
    toast(branch ? t('admin.channelAccounts.branchSaved', { name, branch }) : t('admin.channelAccounts.branchRemoved', { name }))
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  } finally {
    delete branchDrafts.value[k]
    busy.value = ''
  }
}

async function loadAccounts () {
  isLoading.value = true
  try {
    const resp = await api.getChannelAccounts()
    channels.value = (resp.data || []).map((c) => ({ ...c, accounts: c.accounts || [] }))
    setChannelAlerts(channels.value)
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  } finally {
    isLoading.value = false
  }
}

function fbwebChannel () {
  return channels.value.find((c) => c.web_bridge)
}

function openPages (waitFor) {
  pages.value = { ...pages.value, open: true, waitFor }
}

function openLogin (channel, name) {
  if (!channel) return
  pages.value.open = false
  login.value = {
    channel,
    name: name || '',
    locked: !!name,
    started: false,
    status: null,
    token: ''
  }
  // Biết tên tài khoản là bắt đầu luôn: Zalo tạo QR, Facebook mở trình duyệt.
  // Fanpage cần dán token trước; Zalo OA cần bấm nút để mở cửa sổ Zalo.
  if (name && !needsAction(channel)) startLogin()
}

function lockName () {
  if (!isValidAccountName(login.value.name)) {
    toast(t('admin.channelAccounts.invalidName'), 'destructive')
    return
  }
  login.value.locked = true
  if (!needsAction(login.value.channel)) startLogin()
}

function needsAction (channel) {
  return channel.token_login || channel.oauth_login || channel.agent_link
}

// SMS: the gateway asks sms-bridge for a new code (the old one stops working).
async function createLinkCode () {
  const current = login.value
  current.started = true
  try {
    const { data } = await api.linkChannelAgent(current.channel.channel, current.name)
    current.link = { code: data.code, url: data.url || '' }
    loadAccounts()
  } catch (error) {
    current.started = false
    current.status = { status: 'error', message: errorMessage(error) }
  }
}

// SMS: per-branch installer zip. The gateway makes a new link code for each
// download, so the confirm dialog warns first; the zip holds the branch's code.
const installing = ref({ name: '', busy: false })

function askInstaller (name) {
  if (!isValidAccountName(name)) {
    toast(t('admin.channelAccounts.invalidName'), 'destructive')
    return
  }
  if (login.value) closeLogin()
  installing.value = { name, busy: false }
}

async function downloadInstaller () {
  const current = installing.value
  current.busy = true
  try {
    const { blob, filename } = await fetchInstaller(current.name)
    saveBlob(blob, filename)
    toast(t('admin.channelAccounts.smsInstallerDone', { name: current.name }))
    installing.value = { name: '', busy: false }
    loadAccounts()
  } catch (error) {
    current.busy = false
    toast(error?.message || 'Error', 'destructive')
  }
}

function copyText (text) {
  navigator.clipboard?.writeText(text).then(
    () => toast(t('admin.channelAccounts.copied')),
    () => {}
  )
}

// Zalo OA: open Zalo's grant page in a new window (opened inside the click so
// the browser does not block it), then poll the accounts until the bot shows a
// new grant time. Zalo's grant code and our state expire within 15 minutes.
async function connectOAuth () {
  const current = login.value
  const win = window.open('', '_blank')
  current.started = true
  current.status = { status: 'running', message: t('admin.channelAccounts.oauthWaiting') }
  current.before = connectedAt(channels.value, current.channel.channel, current.name)
  current.deadline = Date.now() + OAUTH_TIMEOUT_MS
  try {
    const { data } = await api.startChannelOAuth(current.channel.channel, current.name)
    if (!/^https:\/\//.test(data?.url || '')) throw new Error(t('admin.channelAccounts.oauthNoUrl'))
    if (win) {
      win.opener = null
      win.location.href = data.url
    } else {
      window.open(data.url, '_blank', 'noopener')
    }
    clearTimeout(pollTimer)
    pollTimer = setTimeout(pollOAuth, LOGIN_POLL_MS)
  } catch (error) {
    win?.close()
    current.started = false
    current.status = { status: 'error', message: errorMessage(error) }
  }
}

async function pollOAuth () {
  const current = login.value
  if (!current?.started) return
  await loadAccounts()
  if (login.value !== current) return
  if (oauthFinished(channels.value, current.channel.channel, current.name, current.before)) {
    current.status = { status: 'success', message: t('admin.channelAccounts.loginDone') }
    toast(t('admin.channelAccounts.loginDone'))
    setTimeout(() => login.value === current && closeLogin(), CLOSE_AFTER_SUCCESS_MS)
    return
  }
  if (Date.now() > current.deadline) {
    current.started = false
    current.status = { status: 'error', message: t('admin.channelAccounts.oauthExpired') }
    return
  }
  pollTimer = setTimeout(pollOAuth, LOGIN_POLL_MS)
}

// Fanpage: the bot checks the token with Meta, subscribes the webhook and
// stores it encrypted.
async function connectToken () {
  const current = login.value
  current.started = true
  current.status = { status: 'running', message: t('admin.channelAccounts.checkingToken') }
  try {
    await api.connectChannelToken(current.channel.channel, current.name, current.token.trim())
    current.token = ''
    current.status = { status: 'success', message: t('admin.channelAccounts.loginDone') }
    toast(t('admin.channelAccounts.loginDone'))
    loadAccounts()
    setTimeout(() => login.value === current && closeLogin(), CLOSE_AFTER_SUCCESS_MS)
  } catch (error) {
    current.started = false
    current.status = { status: 'error', message: errorMessage(error) }
  }
}

async function startLogin () {
  const { channel, name } = login.value
  login.value.started = true
  try {
    const resp = await api.startChannelLogin(channel.channel, name)
    if (login.value) login.value.status = resp.data
    schedulePoll()
  } catch (error) {
    if (login.value) login.value.status = { status: 'error', message: errorMessage(error) }
  }
}

function schedulePoll () {
  clearTimeout(pollTimer)
  pollTimer = setTimeout(pollLogin, LOGIN_POLL_MS)
}

async function pollLogin () {
  const current = login.value
  if (!current || !current.started) return
  try {
    const resp = await api.getChannelLogin(current.channel.channel, current.name)
    if (login.value !== current) return
    current.status = resp.data
  } catch (error) {
    if (login.value !== current) return
    current.status = { status: 'error', message: errorMessage(error) }
  }
  if (current.status?.status === 'success') {
    toast(t('admin.channelAccounts.loginDone'))
    loadAccounts()
    // Fanpage Web: the login is only a session; pick its Pages next.
    const next = current.channel.web_bridge ? current.name : null
    setTimeout(() => {
      if (login.value !== current) return
      closeLogin()
      if (next) openPages(next)
    }, CLOSE_AFTER_SUCCESS_MS)
    return
  }
  if (!isLoginFinished(current.status?.status)) schedulePoll()
}

async function cancelLogin () {
  const { channel, name } = login.value
  clearTimeout(pollTimer)
  try {
    const resp = await api.cancelChannelLogin(channel.channel, name)
    if (login.value) login.value.status = { ...resp.data, status: 'cancelled' }
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  }
}

function closeLogin () {
  const current = login.value
  clearTimeout(pollTimer)
  login.value = null
  // Đóng hộp thoại khi trình duyệt Facebook còn mở: dừng phiên để giải phóng RAM.
  if (current?.started && current.channel.browser_login && !isLoginFinished(current.status?.status)) {
    api.cancelChannelLogin(current.channel.channel, current.name).catch(() => {})
  }
}

// Message a customer first: the gateway finds the recipient and returns the
// contact identity it uses; the conversation is created as the current agent.
const compose = ref(null) // { channel, account, to, text, sending, error }

function openCompose (channel, account) {
  compose.value = { channel, account: account.name, to: '', text: '', sending: false, error: '' }
}

function escapeHTML (s) {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])
}

async function sendFirstMessage () {
  const c = compose.value
  c.sending = true
  c.error = ''
  try {
    const { data: who } = await api.resolveChannelRecipient(c.channel.channel, c.account, c.to.trim())
    const html = c.text.trim().split('\n').map((line) => `<p>${escapeHTML(line)}</p>`).join('')
    let uuid = who.conversation_uuid
    if (uuid) {
      await api.sendMessage(uuid, { message: html, private: false, sender_type: 'agent', attachments: [], mentions: [] })
    } else {
      const resp = await api.createConversation({
        inbox_id: who.inbox_id,
        contact_email: who.contact_email,
        first_name: who.first_name,
        last_name: who.last_name,
        external_user_id: who.external_user_id,
        reuse_contact: true,
        initiator: 'agent',
        subject: who.first_name,
        content: html
      })
      uuid = resp.data.data.uuid
    }
    compose.value = null
    router.push({ name: 'inbox-conversation', params: { type: 'all', uuid } })
  } catch (error) {
    if (compose.value) compose.value.error = errorMessage(error)
  } finally {
    if (compose.value) compose.value.sending = false
  }
}

async function reconnect (channel, name) {
  busy.value = key(channel, name)
  try {
    await api.restartChannelAccount(channel.channel, name)
    await loadAccounts()
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  } finally {
    busy.value = ''
  }
}

function askRemove (channel, name) {
  purgeConfirm.value = ''
  removing.value = { channel, name }
}

// Delete for good: the bot stops, Libredesk archives then deletes the inbox (conversations,
// messages, files, contacts only it had), the gateway forgets the account. The archive stays 30 days.
async function confirmPurge () {
  const { channel, name } = removing.value
  purging.value = true
  try {
    const res = await api.purgeChannelAccount(channel.channel, name, purgeConfirm.value.trim())
    const inbox = res.data?.inbox
    toast(inbox
      ? t('admin.channelAccounts.purge.done', { conversations: inbox.conversations, files: inbox.files })
      : t('admin.channelAccounts.purge.doneEmpty'))
    removing.value = null
    await loadAccounts()
    pages.value.reload++
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  } finally {
    purging.value = false
  }
}

async function confirmRemove () {
  const { channel, name } = removing.value
  removing.value = null
  try {
    await api.removeChannelAccount(channel.channel, name)
    await loadAccounts()
    pages.value.reload++ // the chooser, if open, shows the Page as free again
  } catch (error) {
    toast(errorMessage(error), 'destructive')
  }
}

onMounted(() => {
  loadAccounts()
  loadCallSettings()
  loadBranchSettings()
  loadEgress()
  listTimer = setInterval(loadAccounts, LIST_REFRESH_MS)
})

onUnmounted(() => {
  clearInterval(listTimer)
  closeLogin()
})
</script>
