# تثبيت خدمة المسح الضوئي لأرشيف كلية الأسباط على جهاز موظف الأرشيف (Windows 10/11).
# يُشغَّل بحساب الموظف نفسه (لا مدير)، لأن الخدمة تشفّر صفحاتها المؤقتة بمفتاح هذا الحساب (DPAPI).
#
#   powershell -ExecutionPolicy Bypass -File install.ps1 -Origin "https://<عنوان النظام>"
#   -Origin  عنوان النظام كما يظهر في المتصفح (يمكن تكراره لاحقاً: python -m asbat_scanner origins add ...)
#   -NoStartup  لا تُضف مهمة التشغيل التلقائي عند تسجيل الدخول
param(
    [string[]]$Origin = @("http://localhost:3000"),
    [switch]$NoStartup
)
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path

$python = (Get-Command py -ErrorAction SilentlyContinue)
if (-not $python) { $python = (Get-Command python -ErrorAction SilentlyContinue) }
if (-not $python) { throw "Python 3.11+ غير مثبّت. ثبّته من python.org ثم أعد التشغيل." }

# بيئة مستقلة للخدمة فقط؛ لا تمس بيئة الخادم.
if (-not (Test-Path "$here\.venv")) { & $python.Source -m venv "$here\.venv" }
& "$here\.venv\Scripts\python.exe" -m pip install --disable-pip-version-check -q -r "$here\requirements.txt"

Push-Location $here
try {
    foreach ($item in $Origin) { & "$here\.venv\Scripts\python.exe" -m asbat_scanner origins add $item | Out-Null }
    & "$here\.venv\Scripts\python.exe" -m asbat_scanner origins
} finally { Pop-Location }

if (-not $NoStartup) {
    # مهمة مجدولة بحساب المستخدم عند تسجيل الدخول؛ الخدمة تستمع على 127.0.0.1 فقط.
    $action = New-ScheduledTaskAction -Execute "$here\.venv\Scripts\pythonw.exe" -Argument "-m asbat_scanner run" -WorkingDirectory $here
    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
    Register-ScheduledTask -TaskName "AsbatScanner" -Action $action -Trigger $trigger -Description "Asbat archive scanning service (127.0.0.1 only)" -Force | Out-Null
}

# --- اختصار «اقتران السكنر» على سطح المكتب: يعرض رمز اقتران جديداً بنافذة ---
$desktop = [Environment]::GetFolderPath("Desktop")
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut((Join-Path $desktop "Asbat Scanner - Pair.lnk"))
$link.TargetPath = "$here\.venv\Scripts\pythonw.exe"
$link.Arguments = "-m asbat_scanner pair"
$link.WorkingDirectory = $here
$link.Description = "Show a new Asbat Scanner pairing code"
$link.Save()
if (-not $NoStartup) {
    Write-Host "سُجّلت مهمة AsbatScanner لتعمل عند تسجيل الدخول."
}
Write-Host "للاقتران: افتح اختصار «اقتران السكنر» على سطح المكتب، يظهر الرمز بنافذة، واكتبه في نافذة «مسح ضوئي» بالنظام."

