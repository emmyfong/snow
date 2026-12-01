package main

// stopHint is the PowerShell command that stops a running Snow server: one
// too old to restart itself, or one that holds the socket lock but cannot be
// reached. It ends only snow.exe processes started as the server, not other
// snow windows.
const stopHint = `Get-CimInstance Win32_Process -Filter "Name='snow.exe'" | Where-Object CommandLine -match ' server$' | ForEach-Object { Stop-Process -Id $_.ProcessId }`
