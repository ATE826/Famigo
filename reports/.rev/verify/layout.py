from docx.table import Table
def split_table(t, first, caption, ref):
 root=t._tbl; elements=list(root.tr_lst)
 rest=deepcopy(root)
 for tr in list(rest.tr_lst)[1:first+1]:rest.remove(tr)
 for tr in elements[first+1:]:root.remove(tr)
 for tc in list(root.tr_lst)[-1].tc_lst:
  props=tc.get_or_add_tcPr();b=props.find(qn('w:tcBorders'))
  if b is None:b=OxmlElement('w:tcBorders');props.append(b)
  bd=OxmlElement('w:bottom');bd.set(qn('w:val'),'nil');b.append(bd)
 bd=OxmlElement('w:bottom');bd.set(qn('w:val'),'nil');pr=root.tblPr
 borders=pr.find(qn('w:tblBorders'))
 if borders is None:borders=OxmlElement('w:tblBorders');pr.append(borders)
 prev=borders.find(qn('w:bottom'))
 if prev is not None:borders.remove(prev)
 borders.append(bd)
 cap=deepcopy(ref._p);texts=cap.xpath('.//w:t');texts[0].text='Продолжение таблицы '+caption
 for el in texts[1:]:el.text=''
 cap.get_or_add_pPr().append(OxmlElement('w:pageBreakBefore'))
 root.addnext(cap);cap.addnext(rest)
t1,t2=d.tables[7:9]
split_table(t1,2,'3.1',P[137])
split_table(t2,4,'3.2',P[139])
# Updated appendix and corresponding expected values.
put(176,(w/'appendix.mjs').read_text(encoding='utf-8-sig').strip())
tt=next(t for t in d.tables if len(t.rows)>1 and t.rows[1].cells[0].text=='М1')
settext(tt.rows[4].cells[1].paragraphs[0],'Без даты при s=1250.75; с датой при s=0')
settext(tt.rows[4].cells[2].paragraphs[0],'null для обеих строк')
settext(tt.rows[4].cells[3].paragraphs[0],'null в обеих проверках')
d.save(w/'expanded.docx')

