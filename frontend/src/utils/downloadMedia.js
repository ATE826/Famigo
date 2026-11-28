import { mediaBlob } from "../api/client";

export async function downloadChatMedia(familyId, chatId, media) {
  const blob = await mediaBlob(
    `/families/${familyId}/chats/${chatId}/media/${media.id}`,
  );
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download =
    media.name
      ?.replace(/[\\/:*?"<>|]/g, "_")
      .split("")
      .filter((char) => char.charCodeAt(0) >= 32)
      .join("")
      .trim() || "Famigo";
  link.hidden = true;
  document.body.append(link);
  link.click();
  link.remove();
  // Safari may consume the blob after the click handler returns.
  setTimeout(() => URL.revokeObjectURL(url), 60000);
}
