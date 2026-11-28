import {useEffect,useState} from 'react';
import {Link,useNavigate,useParams,useSearchParams} from 'react-router-dom';
import {useData} from '../../store/DataContext';
import Avatar from '../../components/Avatar/Avatar';
import Page from '../../components/Page/Page';
import PageHeader from '../../components/PageHeader/PageHeader';
import Button from '../../components/Button/Button';
import {errorText} from '../../api/client';
import {getLocale,t} from '../../i18n';
import styles from './EventDetail.module.css';
export default function EventDetail(){
 const {id}=useParams(),[query]=useSearchParams(),navigate=useNavigate();const {getEvent,removeEvent,members,currentUserId}=useData();
 const [state,setState]=useState(null),[confirm,setConfirm]=useState(false),[busy,setBusy]=useState(false),[error,setError]=useState('');
 useEffect(()=>{let active=true;getEvent(id).then(event=>{if(active)setState({id,event});}).catch(e=>{if(active)setState({id,error:errorText(e)});});return()=>{active=false;};
 // eslint-disable-next-line react-hooks/exhaustive-deps
 },[id]);
 if(state?.id!==id)return <Page><p role="status">{t('common.loading')}</p></Page>;
 if(state.error)return <Page><PageHeader title={t('calendarExtra.details')} to="/calendar"/><p role="alert">{state.error}</p></Page>;
 const event=state.event,me=members.find(m=>m.id===currentUserId);
 const manage=event.createdBy===currentUserId||['Owner','Admin'].includes(me?.role);
 const occurrence=new Date(query.get('at')||event.startsAt);const at=Number.isNaN(occurrence.getTime())?new Date(event.startsAt):occurrence;
 const people=event.memberIds.map(id=>members.find(m=>m.id===id)).filter(Boolean);
 async function remove(){setBusy(true);setError('');try{await removeEvent(id);navigate('/calendar',{replace:true});}catch(e){setError(errorText(e));setBusy(false);}}
 return <Page><PageHeader title={t('calendarExtra.details')} to="/calendar"/><article className={styles.card}>
 <h1>{event.title}</h1><p>{at.toLocaleString(getLocale(),{dateStyle:'full',timeStyle:'short'})}</p>
 {event.endsAt&&<p>{t('calendarExtra.ends')}: {new Date(at.getTime()+new Date(event.endsAt).getTime()-new Date(event.startsAt).getTime()).toLocaleString(getLocale())}</p>}
 {event.description&&<p className={styles.description}>{event.description}</p>}
 <dl><dt>{t('eventCreate.place')}</dt><dd>{event.place?t(`eventCreate.places.${event.place}`):'—'}</dd><dt>{t('eventCreate.reminder')}</dt><dd>{t(event.reminderMinutes?`calendarExtra.reminder${event.reminderMinutes}`:'calendarExtra.none')}</dd><dt>{t('calendarExtra.repeat')}</dt><dd>{event.recurrence.frequency?`${t(`calendarExtra.${event.recurrence.frequency}`)} × ${event.recurrence.interval}`:t('calendarExtra.none')}</dd></dl>
 {event.recurrence.frequency&&<><p>{event.recurrence.timeZone}</p>{event.recurrence.weekdays?.length>0&&<p>{event.recurrence.weekdays.map(d=>new Intl.DateTimeFormat(getLocale(),{weekday:'long'}).format(new Date(2024,0,7+d))).join(', ')}</p>}{event.recurrence.until&&<p>{t('calendarExtra.until')}: {event.recurrence.until}</p>}<p>{t('calendarExtra.series')}</p></>}
 <h2>{t('eventCreate.members')}</h2><ul className={styles.people}>{people.map(m=><li key={m.id}><Link to={`/more/family/${m.id}`}><Avatar userId={m?.id} letter={m.letter} tone={m.tone} photo={m.photo} size={36}/>{m.name}</Link></li>)}</ul>
 <p>{t('calendarExtra.author')}: {members.find(m=>m.id===event.createdBy)?.name??t('common.formerMember')}</p>
 {error&&<p role="alert">{error}</p>}
 {manage&&<div className={styles.actions}><Link to={`/calendar/event/${id}/edit`}>{t('calendarExtra.edit')}</Link><Button type="button" disabled={busy} onClick={()=>setConfirm(true)}>{t('common.delete')}</Button></div>}
 {confirm&&<section className={styles.confirm} aria-label={t('calendarExtra.confirmDelete')}><p>{t('calendarExtra.confirmDelete')}</p><div className={styles.actions}><Button type="button" disabled={busy} onClick={remove}>{t('common.delete')}</Button><Button type="button" disabled={busy} onClick={()=>setConfirm(false)}>{t('common.cancel')}</Button></div></section>}
 </article></Page>;
}
