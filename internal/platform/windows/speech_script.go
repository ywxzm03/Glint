package windows

const speechScript = `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$reader = New-Object System.IO.StreamReader -ArgumentList ([Console]::OpenStandardInput()), ([System.Text.Encoding]::UTF8)
try {
  $text = $reader.ReadToEnd()
} finally {
  $reader.Dispose()
}
if ([String]::IsNullOrWhiteSpace($text)) {
  exit 2
}
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
  $culture = [Globalization.CultureInfo]::GetCultureInfo($env:GLINT_SPEECH_LANGUAGE)
  $voice = $synth.GetInstalledVoices($culture) | Where-Object { $_.Enabled } | Select-Object -First 1
  if ($null -ne $voice) {
    $synth.SelectVoice($voice.VoiceInfo.Name)
  }
  $synth.SetOutputToDefaultAudioDevice()
  Register-ObjectEvent -InputObject $synth -EventName SpeakStarted -SourceIdentifier SpeechStarted
  Register-ObjectEvent -InputObject $synth -EventName SpeakCompleted -SourceIdentifier SpeechCompleted
  $null = $synth.SpeakAsync($text)
  $notification = Wait-Event -Timeout 8
  if ($null -eq $notification) {
    throw 'Windows speech did not start'
  }
  if ($notification.SourceIdentifier -eq 'SpeechStarted') {
    [Console]::WriteLine('started')
    $completed = Wait-Event -SourceIdentifier SpeechCompleted
  } else {
    $completed = $notification
  }
  if ($null -ne $completed.SourceEventArgs.Error) {
    throw $completed.SourceEventArgs.Error
  }
  if ($notification.SourceIdentifier -ne 'SpeechStarted' -or $completed.SourceEventArgs.Cancelled) {
    throw 'Windows speech was interrupted'
  }
} finally {
  $synth.Dispose()
}
`
