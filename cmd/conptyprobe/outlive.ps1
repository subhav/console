# For now: ways to start a program so that it outlives the ssh login it's started in.
Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
public class J {
  [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)] struct SI { public int cb; public string a,b,c; public int d,e,f,g,h,i,j,k; public short l,m; public IntPtr n,o,p,q; }
  [StructLayout(LayoutKind.Sequential)] struct PI { public IntPtr p,t; public int pid,tid; }
  [DllImport("kernel32", CharSet=CharSet.Unicode, SetLastError=true)] static extern bool CreateProcessW(string a, System.Text.StringBuilder b, IntPtr c, IntPtr d, bool e, uint f, IntPtr g, string h, ref SI s, out PI p);
  [DllImport("kernel32", SetLastError=true)] static extern bool IsProcessInJob(IntPtr p, IntPtr j, out bool r);
  [DllImport("kernel32", SetLastError=true)] static extern bool QueryInformationJobObject(IntPtr j, int c, byte[] b, int n, IntPtr r);
  [DllImport("kernel32")] static extern IntPtr GetCurrentProcess();
  public static string Job() { bool r; IsProcessInJob(GetCurrentProcess(), IntPtr.Zero, out r); var b = new byte[144]; bool ok = QueryInformationJobObject(IntPtr.Zero, 9, b, 144, IntPtr.Zero); return "in a job: " + r + ", limits " + (ok ? "0x" + BitConverter.ToUInt32(b, 16).ToString("x") : "error " + Marshal.GetLastWin32Error()); }
  public static string Start(string line, uint flags) { var s = new SI(); s.cb = Marshal.SizeOf(s); PI p; return CreateProcessW(null, new System.Text.StringBuilder(line), IntPtr.Zero, IntPtr.Zero, false, flags, IntPtr.Zero, null, ref s, out p) ? "pid " + p.pid : "error " + Marshal.GetLastWin32Error(); }
}
'@
[J]::Job()
'plain        ' + [J]::Start('ping -n 101 127.0.0.1', 0x08000000)
'breakaway    ' + [J]::Start('ping -n 102 127.0.0.1', 0x09000000)
'wmi          ' + (Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{CommandLine = 'ping -n 103 127.0.0.1'} | Select-Object ReturnValue, ProcessId | Out-String).Trim()
$a = New-ScheduledTaskAction -Execute ping -Argument '-n 104 127.0.0.1'
Register-ScheduledTask -TaskName outlive -Action $a -Force | Out-Null
Start-ScheduledTask outlive
Start-Sleep 2
'task         ' + (Get-ScheduledTask outlive).State
