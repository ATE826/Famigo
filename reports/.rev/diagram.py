from PIL import Image,ImageDraw,ImageFont
from pathlib import Path
w=Path(__file__).parent
def font(n,b=False):return ImageFont.truetype('C:/Windows/Fonts/'+('arialbd.ttf' if b else 'arial.ttf'),n)
def diagram(name,rows,legend):
 im=Image.new('RGB',(1650,len(rows)*148+70),'white');dr=ImageDraw.Draw(im)
 for i,(a,conn,b) in enumerate(rows):
  y=24+i*148
  for x,v in [(10,a),(1055,b)]:
   dr.rounded_rectangle((x,y,x+580,y+110),radius=12,fill='#f2f4ef',outline='#54664c',width=3)
   v1,v2=v.split('|');dr.text((x+290,y+38),v1,font=font(35,True),anchor='mm',fill='#232b23')
   dr.text((x+290,y+80),v2,font=font(28),anchor='mm',fill='#333333')
  dr.line((595,y+72,1040,y+72),fill='#54664c',width=4);dr.polygon([(1040,y+72),(1020,y+64),(1020,y+80)],fill='#54664c');dr.text((818,y+40),conn,anchor='mm',font=font(27),fill='#202020')
 dr.text((20,len(rows)*148+22),legend,font=font(26),fill='#32442f');im.save(w/(name+'.png'))
diagram('architecture',[
('Браузер|React, Router, DataProvider','HTTPS · страницы и /api','Веб-сервер|nginx раздаёт сборку'),
('nginx|маршрут /api','HTTP и WebSocket','Go API|Gin, прикладные сервисы'),
('Go API|проверка членства и роли','чтение и запись','PostgreSQL|данные семьи, медиа чата'),
('Go API|сценарии с внешней доставкой','запросы к сервисам','Почта, AI, Web Push|коды, рецепты, уведомления')],'В разработке /api проксирует Vite. В production перед nginx предусмотрен Caddy.')
diagram('model',[
('Пользователь|userId','1 : N','Членство в семье|userId, familyId, роль'),
('Семейная группа|familyId','1 : N','Членство в семье|участники группы'),
('Семейная группа|общий контекст','1 : N для каждого вида','Дом / операция / событие|объекты принадлежат семье'),
('Дом|homeId','1 : N для каждого вида','Продукт / задача|данные конкретного дома'),
('Чат|семейный или личный','1 : N','Сообщение|отправитель, время, содержимое')],'Связи показаны для сущностей, с которыми работает клиент. Каждая строка читается слева направо.')

