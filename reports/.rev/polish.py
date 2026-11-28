def rm(par):
 e=par._p;e.getparent().remove(e)
def pre(s):
 return next(pp for pp in d.paragraphs if pp.text.startswith(s))
for i in [60,61,62,79,80,81,85,86,87]:rm(P[i])
for pp in d.paragraphs:
 if pp.text.startswith('Главная страница —') or pp.text.startswith('Рисунок 2.4'):pp.text=pp.text.replace('2.4','2.3')
 if pp.text.startswith('Для расширенной приёмки'):pp.text='Для расширенной приёмки задана семья из трёх человек с квартирой и дачей. В квартире есть дело «Полить цветы» и три продукта, на даче запасов нет. Часовой пояс браузера — Europe/Moscow. В таблице 3.2 приведены результаты прогона на управляемых ответах API.'
 if pp.text.startswith('Дополнительно запущены'):pp.text='Штатные Go-тесты пакетов calendar, budget, subscriptions, foodpolicy и families завершились со статусом ok. Это командные проверки серверных правил. Например, клиент предлагает напоминание за 30 минут, а TestScheduleValidation принимает 30 минут и отвергает 10. Серверный прогон с отдельной PostgreSQL в эти результаты не входит.'
 if pp.text.startswith('Сборка Vite завершилась'):pp.text='Сборка Vite прошла. Основной JavaScript-файл занимает 981,60 кБ до сжатия и 311,89 кБ при gzip. Файл обработки HEIC занимает 1 352,13 кБ до сжатия. Сборщик предупредил о фрагментах крупнее 500 кБ. Дальнейшая проверка — измерить время первого действия на телефоне и эффект отложенной загрузки редко посещаемых страниц.'
 if pp.text.startswith('Для проверки выбран') or pp.text.startswith('Следующий этап для команды'):rm(pp)
 if pp.text.startswith('Архитектура клиент-серверного обмена'):pp.text='Рисунок 2.1 показывает путь данных от браузера до постоянного хранения. Для записи продукта используется REST: экрану нужен явный ответ о результате. В переписке HTTP служит для первоначальной истории и вложений, а WebSocket доставляет изменения в уже открытый чат [7, 11].'
 if pp.text.startswith('Для согласования интерфейса'):pp.text='В контракте userId обозначает человека, familyId ограничивает доступ группой, homeId определяет принадлежность продуктов и дел. Эти идентификаторы преобразуются в src/api/mappers.js. Ошибка в выборе контекста видна, например, когда в холодильнике дачи оказываются продукты квартиры.'
# Replace sample merge field with plain text, retaining the paragraph's numbering.
for cell in d.tables[1].rows[19].cells:
 for pp in cell.paragraphs:
  if 'Архитектура клиента' in pp.text:
   pp.clear();r=pp.add_run('Архитектура клиента, семейные сценарии, адаптивная вёрстка и интеграция с API');r.font.name='Times New Roman';r.font.size=Pt(12)
sources=[
'Команда Famigo. Описание продукта и распределение ролей. README.md; _docs/README.md. 2026.',
'Команда Famigo. Концепция продукта и проверка гипотез. _docs/1st semester/week-2 и week-3. 2026.',
'Cozi. Family Organizer App Features. URL: https://www.cozi.com/feature-overview/ (28.11.2026).',
'FamilyWall. Digital family calendar and organizer. URL: https://www.familywall.com/ (28.11.2026).',
'Google. Как предоставить доступ к календарю. URL: https://support.google.com/calendar/answer/37082?hl=ru (28.11.2026).',
'Команда Famigo. Экономика семейных тарифов. _docs/economics.md. Редакция от 21.11.2026.',
'Famigo. Клиентское приложение. Исходный код frontend/src и руководство frontend/README.md. 28.11.2026.',
'Команда Famigo. Пользовательские истории, проверка MVP и план роста. _docs/1st semester/week-8, week-9, week-12–14. 2026.',
'Команда Famigo. Brand Board; Famigo MVP Design; Famigo Pitch Deck. Каталоги frontend и _docs/2nd semester. 2026.',
'Команда Famigo. Планирование международного расширения. Отчет_Пр14_Famigo.docx. 2026.',
'Famigo. Серверные модули, тесты и развёртывание. backend/internal, deployment, docker-compose.yml. 28.11.2026.',
'Famigo. Пользовательские документы и условия Web Push. _docs/legal/2026-11-27. 27.11.2026.']
inref=False;i=0
for pp in d.paragraphs:
 if pp.text=='СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ':inref=True;continue
 if pp.text=='ПРИЛОЖЕНИЕ А':inref=False
 if inref and pp.style.name=='Текст РПЗ':
  pp.text=f'{i+1}. '+sources[i];pp.paragraph_format.space_after=Pt(0);i+=1
assert i==12
d.save(W/'expanded.docx')

