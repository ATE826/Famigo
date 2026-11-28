import { t } from "../i18n";

export function messageMedia(message) {
  const details = message.details ?? {};
  return details.mediaItems?.length
    ? details.mediaItems
    : details.media
      ? [details.media]
      : [];
}

export function messageCopyText(message) {
  const details = message.details ?? {};
  if (details.recipe) {
    const recipe = details.recipe;
    return [
      recipe.title,
      ...recipe.ingredients.map((item) => `${item.name} — ${item.amount}`),
      "",
      t("chatRich.steps"),
      ...recipe.steps.map((step, index) => `${index + 1}. ${step}`),
    ].join("\n");
  }
  return details.caption || message.text || "";
}

// Shared edits must preserve this account's personal attachment hiding.
export function withHiddenMedia(message, hiddenIds = []) {
  const items = messageMedia(message);
  if (!hiddenIds.length || !items.length || message.deleted) return message;
  const remaining = items.filter((item) => !hiddenIds.includes(item.id));
  if (!remaining.length)
    return { ...message, text: "", details: {}, deleted: true };
  const details = {
    ...message.details,
    media: undefined,
    mediaItems: undefined,
  };
  if (remaining.length === 1) details.media = remaining[0];
  else details.mediaItems = remaining;
  return {
    ...message,
    details,
    text: details.caption || remaining.map((item) => item.name).join(", "),
  };
}

export async function copyMessageText(text) {
  if (navigator.clipboard?.writeText)
    return navigator.clipboard.writeText(text);
  const input = document.createElement("textarea");
  input.value = text;
  input.style.cssText = "position:fixed;left:-9999px;top:0";
  input.readOnly = true;
  document.body.append(input);
  input.select();
  try {
    if (!document.execCommand("copy"))
      throw new Error(t("chatRich.copyFailed"));
  } finally {
    input.remove();
    window.getSelection()?.removeAllRanges();
  }
}
