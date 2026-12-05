function Start-ProbeProcess {
    param([string]$Executable,[string[]]$Arguments,[string]$OutputPath,[string]$ErrorPath)
    $process=Start-Process -FilePath $Executable -WindowStyle Hidden -ArgumentList $Arguments -RedirectStandardOutput $OutputPath -RedirectStandardError $ErrorPath -PassThru
    # Windows PowerShell can lose the exit status when Start-Process returns
    # a Process whose handle has not been opened before the child exits.
    $null=$process.Handle
    return $process
}
