import { ref } from 'vue'
import {
  eventNote,
  friendRequestState,
  isOmnichannelInbox,
  listPreviewSource,
  omniChannel,
  previewParts,
  quoteTarget as coreQuoteTarget,
  richCard
} from '@omni-core'

// omnichannel: the pure helpers (gateway inbox names, group senders, owner
// replies, stickers, quote replies, reactions) live in omni-core, shared with
// the Vetgo app. Only Vue state stays here.
export {
  groupSender,
  stripGroupSender,
  senderAvatarURL,
  isOmnichannelInbox,
  omniChannel,
  ownerReply,
  ownerPreview,
  isSticker,
  imagePreviewSrc,
  isStickerOnly,
  quoteText,
  quoteHTML,
  replyQuote,
  customerQuote,
  quotePreview,
  REACTION_CHOICES,
  nextReaction,
  canRecallInbox
} from '@omni-core'

// Quote replies: one target at a time, tied to its conversation.
export const replyTarget = ref(null) // { conversationUUID, uuid, author, text }

// quoteTarget builds the reply target for an incoming message of a conversation.
export function quoteTarget(conversationUUID, message) {
  return { conversationUUID, ...coreQuoteTarget(message) }
}

// Gateway notes and structured messages drawn like the Vetgo app (omni-core
// eventNote, richCard). Only in gateway inboxes: a staff note in an email inbox
// that starts with 📞 stays a note.

// hasOmniMarkers: the gateway of this conversation tags its notes with
// meta.omni_event, so an untagged note written after the marker date is staff's.
export function hasOmniMarkers(messages) {
  return (messages || []).some((m) => m?.private && typeof m?.meta?.omni_event === 'string')
}

export function omniEventNote(message, conversation, markersSeen) {
  return isOmnichannelInbox(conversation) ? eventNote(message, { markersSeen }) : null
}

export function omniRichCard(message, conversation) {
  return isOmnichannelInbox(conversation) ? richCard(message) : null
}

// i18n key of the button that opens a rich card's link ('' = no button label of its own).
const RICH_ACTIONS = {
  link: 'conversation.omni.rich.openLink',
  contact: 'conversation.omni.rich.viewQr',
  location: 'conversation.omni.rich.openMap',
  video: 'conversation.omni.rich.openVideo',
  bank: 'conversation.omni.rich.viewCard'
}

export function richActionKey(kind) {
  return RICH_ACTIONS[kind] || 'conversation.omni.rich.open'
}

// Conversation list preview for gateway inboxes, like the Vetgo app: the group
// member's name, the kind of the last message (omni-core previewParts: image,
// sticker, call, link, poll...) for an icon, and the text without the emoji.
// null for other inboxes.
const GROUP_SENDER = /^\[([^\]]+)\]:\s*/

export function omniListPreview(conversation) {
  if (!isOmnichannelInbox(conversation)) return null
  // Not a Libredesk activity line ("System marked …"): the last real message instead.
  const text = listPreviewSource(conversation).text
  const sender = GROUP_SENDER.exec(text)
  const parts = previewParts(sender ? text.slice(sender[0].length) : text)
  return { sender: sender?.[1] || '', kind: parts.kind, innerKind: parts.innerKind || null, text: parts.text }
}

// lastMessageByStaff (omni-core): the last message is a reply a staff member
// wrote, not a gateway note or a Libredesk activity line, which Libredesk also
// counts as the agent's.
export { lastMessageByStaff, listPreviewSource } from '@omni-core'

// canAcceptFriend: a customer's Zalo friend request card (omni-core richCard
// kind 'friend') in a Zalo 1-1 conversation can be accepted from the inbox
// (gateway POST /gw/conversations/{uuid}/friend/accept). Zalo refuses calls
// between strangers, so this is also what makes calling possible.
export function canAcceptFriend(card, message, conversation) {
  return (
    card?.kind === 'friend' &&
    message?.type === 'incoming' &&
    !message?.private &&
    omniChannel(conversation) === 'zalo'
  )
}

// friendRequestAction: what the friend request card offers, read from the
// conversation's messages (omni-core friendRequestState) so a reload keeps it:
// 'accept' while the request is pending, 'accepted' once the agent or the
// phone accepted it, '' when it is withdrawn, rejected, unfriended or replaced
// by a newer request, or when the card is not a Zalo friend request.
export function friendRequestAction(card, message, conversation, messages) {
  if (!canAcceptFriend(card, message, conversation)) return ''
  const list = messages || []
  const state = friendRequestState(list, message, { markersSeen: hasOmniMarkers(list) })
  return state === 'open' ? 'accept' : state === 'accepted' ? 'accepted' : ''
}
