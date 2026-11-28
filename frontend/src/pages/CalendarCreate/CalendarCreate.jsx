import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import Avatar from "../../components/Avatar/Avatar";
import Button from "../../components/Button/Button";
import FormScreen from "../../components/FormScreen/FormScreen";
import Input from "../../components/Input/Input";
import PageHeader from "../../components/PageHeader/PageHeader";
import Select from "../../components/Select/Select";
import { useData } from "../../store/DataContext";
import { errorText } from "../../api/client";
import { todayString } from "../../utils/dates";
import { dateError, formatDate, formatTime, timeError } from "../../utils/validation";
import { t } from "../../i18n";
import styles from "./CalendarCreate.module.css";

function EventForm({initial}) {
  const navigate = useNavigate();
  const [values, setValues] = useState(initial?{title:initial.title,date:initial.date.split("-").reverse().join("."),time:initial.time,desc:initial.description}:{ title: "", date: "", time: "", desc: "" });
  const { members, addEvent } = useData();
  const [place, setPlace] = useState(initial?.place??"apartment");
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState(() => initial?.memberIds??members.slice(0, 3).map((m) => m.id));
  const [errors, setErrors] = useState({});
  const [reminder,setReminder]=useState(initial?.reminderMinutes??'');
  const [frequency,setFrequency]=useState(initial?.recurrence?.frequency??'');
  const [interval,setIntervalValue]=useState(initial?.recurrence?.interval??1);
  const [days,setDays]=useState(initial?.recurrence?.weekdays??[]);
  const [until,setUntil]=useState(initial?.recurrence?.until??'');
  const [custom,setCustom]=useState(Boolean(initial?.recurrence?.weekdays?.length||initial?.recurrence?.until||(initial?.recurrence?.interval>1&&!(initial.recurrence.frequency==='weekly'&&initial.recurrence.interval===2))));


  function handleChange(e) {
    const { name, value } = e.target;
    const formatted =
      name === "date" ? formatDate(value) : name === "time" ? formatTime(value) : value;
    setValues({ ...values, [name]: formatted });
    setErrors({ ...errors, [name]: "" });
  }

  function toggleMember(memberId) {
    setSelected(
      selected.includes(memberId) ? selected.filter((id) => id !== memberId) : [...selected, memberId],
    );
    setErrors({ ...errors, members: "" });
  }

  async function handleSubmit(e) {
    e.preventDefault();
    const found = {
      title: values.title.trim() ? "" : t("eventCreate.nameRequired"),
      date: dateError(values.date),
      time: timeError(values.time),
      members: selected.length ? "" : t("eventCreate.membersRequired"),
    };
    setErrors(found);
    if (!Object.values(found).every((message) => !message) || busy) return;
    setBusy(true);
    try {
      await addEvent({
        title: values.title.trim(),
        date: values.date,
        time: values.time,
        description: values.desc.trim(),
        place,
        memberIds: selected,
        duration:initial?.endsAt?new Date(initial.endsAt).getTime()-new Date(initial.startsAt).getTime():null,
        reminderMinutes:reminder===''?null:Number(reminder),
        recurrence:frequency?{frequency,interval:Number(interval),weekdays:frequency==='weekly'?days:[],until,timeZone:initial?.recurrence?.timeZone??Intl.DateTimeFormat().resolvedOptions().timeZone}:{},
      },initial?.seriesId);
      navigate(initial?`/calendar/event/${initial.seriesId}`:"/calendar");
    } catch (error) {
      setErrors({ title: errorText(error) });
      setBusy(false);
    }
  }

  return (
    <FormScreen
      onSubmit={handleSubmit}
      footer={<Button type="submit" disabled={busy}>{t(initial?"common.save":"calendar.create")}</Button>}
    >
      <PageHeader title={t(initial?"calendarExtra.edit":"eventCreate.title")} to="/calendar" icon="close" />

      <Input
        id="title"
        name="title"
        label={t("eventCreate.name")}
        type="text"
        placeholder={t("eventCreate.namePlaceholder")}
        maxLength={60}
        value={values.title}
        onChange={handleChange}
        hint={errors.title}
      />

      <div className={styles.row}>
        <div className={styles.date}>
          <Input
            id="date"
            name="date"
            label={t("eventCreate.date")}
            type="text"
            inputMode="numeric"
            numeric
            placeholder={todayString()}
            maxLength={10}
            value={values.date}
            onChange={handleChange}
            hint={errors.date}
          />
        </div>
        <div className={styles.time}>
          <Input
            id="time"
            name="time"
            label={t("eventCreate.time")}
            type="text"
            inputMode="numeric"
            numeric
            placeholder="00:00"
            maxLength={5}
            value={values.time}
            onChange={handleChange}
            hint={errors.time}
          />
        </div>
      </div>

      <div className={styles.members}>
        <span className={styles.label}>{t("eventCreate.members")}</span>
        <div className={styles.chips}>
          {members.map((m) => {
            const on = selected.includes(m.id);
            return (
              <button
                key={m.id}
                type="button"
                className={`${styles.member} ${on ? styles.on : ""}`}
                aria-pressed={on}
                onClick={() => toggleMember(m.id)}
              >
                <Avatar userId={m?.id} letter={m.letter} tone={m.tone} photo={m.photo} size={26} />
                {m.name}
              </button>
            );
          })}
        </div>
        {errors.members && <span className={styles.error}>{errors.members}</span>}
      </div>

      <Select id="place" label={t("eventCreate.place")} value={place} onChange={(e) => setPlace(e.target.value)}>
        {["apartment", "dacha", "cafe", "restaurant", "other"].map((place) => (
          <option key={place} value={place}>
            {t(`eventCreate.places.${place}`)}
          </option>
        ))}
      </Select>

      <Select id="reminder" label={t("eventCreate.reminder")} value={reminder} onChange={e=>setReminder(e.target.value)}>
        <option value="">{t('calendarExtra.none')}</option>
        {[30,60,120,1440,2880,10080].map(n=><option key={n} value={n}>{t(`calendarExtra.reminder${n}`)}</option>)}
      </Select>
      <Select id="repeat" label={t('calendarExtra.repeat')} value={custom?'custom':frequency+':'+interval} onChange={e=>{if(e.target.value==='custom'){setCustom(true);if(!frequency)setFrequency('weekly');return;}setCustom(false);setDays([]);setUntil('');const [unit,n]=e.target.value.split(':');setFrequency(unit);setIntervalValue(Number(n));}}>
        <option value=":1">{t('calendarExtra.none')}</option>
        {['daily','weekly','monthly','yearly'].map(unit=><option key={unit} value={`${unit}:1`}>{t(`calendarExtra.${unit}`)}</option>)}
        <option value="weekly:2">{t('calendarExtra.biweekly')}</option>
        <option value="custom">{t('calendarExtra.custom')}</option>
      </Select>
      {custom&&<fieldset className={styles.schedule}><legend>{t('calendarExtra.custom')}</legend>
        <Select id="unit" label={t('calendarExtra.unit')} value={frequency} onChange={e=>setFrequency(e.target.value)}><option value="">{t('calendarExtra.none')}</option>{['daily','weekly','monthly','yearly'].map(unit=><option key={unit} value={unit}>{t(`calendarExtra.${unit}`)}</option>)}</Select>
        {frequency&&<><Input id="interval" label={t('calendarExtra.interval')} type="number" min="1" max="365" value={interval} onChange={e=>setIntervalValue(e.target.value)}/>
        {frequency==='weekly'&&<div className={styles.chips}>{[1,2,3,4,5,6,0].map(d=><button type="button" key={d} className={`${styles.member} ${days.includes(d)?styles.on:''}`} aria-pressed={days.includes(d)} onClick={()=>setDays(days.includes(d)?days.filter(n=>n!==d):[...days,d])}>{new Intl.DateTimeFormat(document.documentElement.lang,{weekday:'short'}).format(new Date(2024,0,7+d))}</button>)}</div>}
        <Input id="until" label={t('calendarExtra.until')} type="date" value={until} onChange={e=>setUntil(e.target.value)}/></>}
      </fieldset>}
      {initial&&<p>{t('calendarExtra.series')}</p>}

      <Input
        id="desc"
        name="desc"
        label={t("eventCreate.description")}
        type="text"
        placeholder={t("eventCreate.descriptionPlaceholder")}
        maxLength={200}
        value={values.desc}
        onChange={handleChange}
      />
    </FormScreen>
  );
}

export default function CalendarCreate(){
 const {id}=useParams();const {getEvent}=useData();const [state,setState]=useState(null);
 useEffect(()=>{if(!id)return;let active=true;getEvent(id).then(event=>{if(active)setState({id,event});}).catch(error=>{if(active)setState({id,error:errorText(error)});});return()=>{active=false;};// eslint-disable-next-line react-hooks/exhaustive-deps
 },[id]);
 if(id&&state?.id!==id)return <p role="status">{t('common.loading')}</p>;
 if(state?.error)return <p role="alert">{state.error}</p>;
 return <EventForm key={id??'new'} initial={id?state?.event:undefined}/>;
}
