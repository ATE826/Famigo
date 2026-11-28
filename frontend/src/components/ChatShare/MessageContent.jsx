import { downloadChatMedia } from "../../utils/downloadMedia";
import { useEffect, useRef, useState } from "react";
import { t } from "../../i18n";
import { localizeRecipeAmount } from "../../utils/recipeAmount";
import { mediaBlob } from "../../api/client";
import { useData } from "../../store/DataContext";
import VoicePlayer from "./VoicePlayer";
import { mediaTime } from "../../utils/mediaTime";
import Icon from "../Icon/Icon";
import styles from "./MessageContent.module.css";
import SeekBar from "./SeekBar";

function RoundVideo({ url, duration = 0,onError }) {
  const ref = useRef(null);
  const hide=useRef(null),previewing=useRef(false),played=useRef(false);
  const [poster,setPoster]=useState(""),[controls,setControls]=useState(true);
  const [hasPlayed,setHasPlayed]=useState(false);
  function wake(){setControls(true);clearTimeout(hide.current);if(ref.current&&!ref.current.paused)hide.current=setTimeout(()=>setControls(false),3000);}
  useEffect(()=>()=>clearTimeout(hide.current),[]);
  function preview(video){
    if(played.current)return;
    try{const canvas=document.createElement("canvas");canvas.width=240;canvas.height=240;const side=Math.min(video.videoWidth,video.videoHeight);if(!side)return;canvas.getContext("2d").drawImage(video,(video.videoWidth-side)/2,(video.videoHeight-side)/2,side,side,0,0,240,240);setPoster(canvas.toDataURL("image/jpeg",.8));}catch{/* Fall back to the video frame. */}
  }
  const [playing, setPlaying] = useState(false),
    [position, setPosition] = useState(0),
    [total, setTotal] = useState(duration),
    [failed, setFailed] = useState(false);
  return (
    <div className={styles.round} onPointerMove={wake} onPointerDown={wake} onFocus={wake}>
      <video
        ref={ref}
        src={url}
        playsInline
        preload="auto"
        poster={poster||undefined}
        onLoadedData={e=>{if(!played.current){preview(e.currentTarget);previewing.current=true;e.currentTarget.currentTime=.05;}}}
        onSeeked={e=>{if(previewing.current){preview(e.currentTarget);previewing.current=false;}}}
        onLoadedMetadata={(e) => {
          const value = e.currentTarget.duration;
          if (Number.isFinite(value) && value > 0) setTotal(value);
        }}
        onTimeUpdate={(e) => {if(!previewing.current&&played.current)setPosition(e.currentTarget.currentTime);}}
        onPlay={() => {played.current=true;setHasPlayed(true);previewing.current=false;setPlaying(true);wake();}}
        onPause={() => {setPlaying(false);setControls(true);clearTimeout(hide.current);}}
        onEnded={() => {
          setPlaying(false);
          setPosition(0);
        }}
        onError={() => {setFailed(true);onError?.();}}
      />
      {!hasPlayed&&poster&&<img src={poster} alt="" className={styles.roundPoster}/>}
      <button
        type="button"
        disabled={failed}
        aria-label={t(playing ? "chatRich.pause" : "chatRich.play")}
        onClick={() => {
          if (playing) ref.current.pause();
          else {
            if (ref.current.ended) {
              ref.current.currentTime = 0;
              setPosition(0);
            }
            ref.current.play().catch(() => setFailed(true));
          }
        }}
      >
        <Icon name={playing ? "pause" : "play"} size={28} className={playing&&!controls?styles.hiddenPause:undefined}/>
      </button>
      <span className={styles.roundTime}>
        {failed
          ? t("chatRich.loadFailed")
          : mediaTime(playing || position ? position : total)}
      </span>
      <SeekBar className={styles.roundSeek} value={position} max={total} disabled={!total||failed} onChange={next=>{played.current=true;setHasPlayed(true);wake();ref.current.currentTime=next;setPosition(next);}}/>
    </div>
  );
}
function Media({
  media,
  chatId,
  tile = false,
  onOpenMedia,
  selecting = false,
  selected = false,
}) {
  const { familyId } = useData();
  const [state, setState] = useState({});
  const [attempt,setAttempt]=useState(0);
  function retry(){setState({});setAttempt(n=>n+1);}
  function badMedia(){setState({error:true});if(attempt===0)setAttempt(1);}
  useEffect(() => {
    let active = true,
      url;
    mediaBlob(`/families/${familyId}/chats/${chatId}/media/${media.id}`,{fresh:attempt>0})
      .then((blob) => {
        url = URL.createObjectURL(blob);
        if (active) setState({ url, blob });
        else URL.revokeObjectURL(url);
      })
      .catch(() => {
        if (active) setState({ error: true });
      });
    return () => {
      active = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [familyId, chatId, media.id,attempt]);
  return (
    <div
      data-chat-media-id={media.id}
      className={`${styles.media} ${tile ? styles.tile : ""} ${selecting ? styles.selectingMedia : ""} ${selected ? styles.selectedMedia : ""}`}
      role={selecting ? "checkbox" : undefined}
      aria-checked={selecting ? selected : undefined}
      aria-label={
        selecting ? t("chatRich.selectMedia", { name: media.name }) : undefined
      }
      tabIndex={selecting ? 0 : undefined}
    >
      {selecting && (
        <span className={styles.mediaCheck} aria-hidden="true">
          {selected && <Icon name="check" size={14} />}
        </span>
      )}
      {state.error ? (
        <p role="alert">{t("chatRich.loadFailed")} <button type="button" onClick={retry}>{t("chatRich.retry")}</button></p>
      ) : !state.url ? (
        <p role="status">{t("chatRich.loading")}</p>
      ) : media.kind === "round" ? (
        <RoundVideo key={state.url} url={state.url} duration={media.duration} onError={badMedia}/>
      ) : media.mime.startsWith("audio/") ||
        media.mime === "application/ogg" ? (
        <VoicePlayer
          key={state.url}
          onError={badMedia}
          url={state.url}
          blob={state.blob}
          duration={media.duration}
        />
      ) : media.mime.startsWith("video/") ? (
        <div className={styles.videoPreview}>
          <video src={state.url} controls playsInline preload="metadata" />
          <button
            type="button"
            className={styles.openVideo}
            onClick={(e) => {
              e.currentTarget.parentElement.querySelector("video")?.pause();
              onOpenMedia?.(media, state.url);
            }}
            aria-label={t("chatRich.openVideo")}
          >
            <Icon name="expand" size={20} />
          </button>
        </div>
      ) : media.mime.startsWith("image/") ? (
        <button
          type="button"
          className={styles.imageButton}
          onClick={() => onOpenMedia?.(media, state.url)}
          aria-label={t("chatRich.openImage")}
        >
          <img
            onError={badMedia}
            src={state.url}
            alt={t("chatRich.image")}
            loading="lazy"
            draggable={false}
          />
        </button>
      ) : (
        <button
          type="button"
          className={styles.fileDownload}
          onClick={() =>
            downloadChatMedia(familyId, chatId, media).catch(() =>
              setState((current) => ({ ...current, error: true })),
            )
          }
        >
          <Icon name="download" size={20} />
          {media.name}
        </button>
      )}
    </div>
  );
}
export default function MessageContent({
  message,
  chatId,
  onJumpToMessage,
  onOpenMedia,
  selecting = false,
  selectedMediaIds = [],
}) {
  if (message.deleted) return <i>{t("chatRich.deleted")}</i>;
  const d = message.details ?? {};
  const mediaItems = d.mediaItems?.length
    ? d.mediaItems
    : d.media
      ? [d.media]
      : [];
  return (
    <>
      {d.forwarded && (
        <small className={styles.forwarded}>{t("chatRich.forwarded")}</small>
      )}
      {d.reply && (
        <button
          type="button"
          className={styles.quote}
          onClick={() => onJumpToMessage?.(d.reply.id)}
          aria-label={t("chatRich.jump", { text: d.reply.text })}
        >
          {d.reply.text}
        </button>
      )}
      {mediaItems.length > 0 ? (
        <>
          {mediaItems.length === 1 ? (
            <Media
              media={mediaItems[0]}
              chatId={chatId}
              onOpenMedia={onOpenMedia}
              selecting={selecting}
              selected={selectedMediaIds.includes(mediaItems[0].id)}
            />
          ) : (
            <div className={styles.album} data-count={mediaItems.length}>
              {mediaItems.map((media) => (
                <Media
                  key={media.id}
                  media={media}
                  chatId={chatId}
                  tile
                  onOpenMedia={onOpenMedia}
                  selecting={selecting}
                  selected={selectedMediaIds.includes(media.id)}
                />
              ))}
            </div>
          )}
          {d.caption && <p className={styles.caption}>{d.caption}</p>}
        </>
      ) : d.recipe ? (
        <div className={styles.recipe}>
          <b className={styles.recipeTitle}>{d.recipe.title}</b>
          <span className={styles.recipeMeta}>
            {t("recipes.ai.portions", { count: d.recipe.servings })} ·{" "}
            {t("recipes.minutes", { count: d.recipe.minutes })}
          </span>
          <ul>
            {d.recipe.ingredients.map((i, n) => (
              <li key={n}>
                <span>{i.name}</span>
                <span className={styles.amount}>
                  {localizeRecipeAmount(i.amount)}
                </span>
              </li>
            ))}
          </ul>
          <details>
            <summary>{t("chatRich.steps")}</summary>
            <ol>
              {d.recipe.steps.map((s, n) => (
                <li key={n}>{s}</li>
              ))}
            </ol>
          </details>
        </div>
      ) : (
        message.text
      )}
    </>
  );
}
