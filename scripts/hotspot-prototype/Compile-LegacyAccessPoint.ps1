$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$framework = [System.Runtime.InteropServices.RuntimeEnvironment]::GetRuntimeDirectory()
$references = @(
    [System.WindowsRuntimeSystemExtensions].Assembly.Location,
    ([System.Reflection.Assembly]::Load('System.Runtime, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a').Location),
    ([System.Reflection.Assembly]::Load('System.Threading.Tasks, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a').Location),
    ([System.Reflection.Assembly]::Load('System.Runtime.InteropServices.WindowsRuntime, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a').Location),
    (Join-Path $env:SystemRoot 'System32\WinMetadata\Windows.Foundation.winmd'),
    (Join-Path $env:SystemRoot 'System32\WinMetadata\Windows.Devices.winmd'),
    (Join-Path $env:SystemRoot 'System32\WinMetadata\Windows.Security.winmd'),
    (Join-Path $env:SystemRoot 'System32\WinMetadata\Windows.Networking.winmd')
)
$compiler = New-Object Microsoft.CSharp.CSharpCodeProvider
$parameters = New-Object System.CodeDom.Compiler.CompilerParameters
$parameters.GenerateInMemory = $true
$parameters.ReferencedAssemblies.Add('System.dll') > $null
$parameters.ReferencedAssemblies.Add('System.Core.dll') > $null
foreach ($reference in $references) { $parameters.ReferencedAssemblies.Add($reference) > $null }
try {
    $result = $compiler.CompileAssemblyFromFile($parameters, (Join-Path $PSScriptRoot 'LegacyAccessPoint.cs'))
    if ($result.Errors.HasErrors) { throw (($result.Errors | ForEach-Object { $_.ToString() }) -join "`n") }
    $null = $result.CompiledAssembly
} finally { $compiler.Dispose() }
