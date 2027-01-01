# Opens the app's window on Windows itself, runs commands in it, and takes pictures.
param($console, $results)
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
function Save-Screen($name) {
    $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $picture = New-Object System.Drawing.Bitmap $b.Width, $b.Height
    [System.Drawing.Graphics]::FromImage($picture).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
    $picture.Save("$results\$name.png")
}
$app = Start-Process $console -PassThru -WorkingDirectory $env:USERPROFILE
Start-Sleep 12
Save-Screen window
(New-Object -ComObject WScript.Shell).AppActivate($app.Id)
foreach ($keys in '$PSVersionTable{ENTER}', 'Get-Item C:\none{ENTER}', 'ping -n 2 127.0.0.1{ENTER}', 'cd C:\Windows{ENTER}', 'Get-ChildI') {
    [System.Windows.Forms.SendKeys]::SendWait($keys)
    Start-Sleep 4
}
Save-Screen commands
Stop-Process $app.Id
Copy-Item $env:LOCALAPPDATA\raggedy-console\app.log $results
