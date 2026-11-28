import {Link} from 'react-router-dom';
import Avatar from '../../components/Avatar/Avatar';
import {useData} from '../../store/DataContext';
import {t} from '../../i18n';
import styles from './Calendar.module.css';
export default function EventCard({event}){
 const {members}=useData();const people=(event.memberIds??[]).map(id=>members.find(m=>m.id===id)).filter(Boolean);
 const content=<><span className={`${styles.eventLine} ${event.allDay?styles.eventLineBirthday:''}`}/><div className={styles.eventText}><span className={styles.eventTime}>{event.time}</span><span className={styles.eventTitle}>{event.title}</span><span className={styles.avatars} aria-label={people.map(m=>m.name).join(', ')}>{people.slice(0,3).map(m=><Avatar userId={m?.id} key={m.id} letter={m.letter} tone={m.tone} photo={m.photo} size={26}/>)}{people.length>3&&<span className={styles.morePeople}>+{people.length-3}</span>}</span></div></>;
 return event.seriesId?<Link className={styles.event} to={`/calendar/event/${event.seriesId}?at=${encodeURIComponent(event.startsAt)}`} aria-label={t('calendarExtra.open',{title:event.title})}>{content}</Link>:<div className={styles.event}>{content}</div>;
}
