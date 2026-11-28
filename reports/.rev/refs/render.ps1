$ErrorActionPreference='Stop'
$w=New-Object -ComObject Word.Application
$w.Visible=$false
$w.DisplayAlerts=0
try {
 $d=$w.Documents.Open((Join-Path $PSScriptRoot 'expanded.docx'),$false,$false)
 foreach ($t in $d.TablesOfContents){$t.Update()}
 $d.Repaginate()
 foreach ($t in $d.TablesOfContents){$t.UpdatePageNumbers()}
 $d.Save()
 $d.ExportAsFixedFormat((Join-Path $PSScriptRoot 'check.pdf'),17)
 $d.Close(0)
}finally{$w.Quit()}
