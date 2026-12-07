# Optional helper to vendor @vladmandic/face-api and its neural-network weights locally
# under frontend/vendor/face-api for 100% offline / air-gapped deployments.
# Run from the repository root: powershell -ExecutionPolicy Bypass -File scripts/download-face-models.ps1

$ErrorActionPreference = "Stop"
$baseDir = Join-Path $PSScriptRoot "..\frontend\vendor\face-api"
$modelDir = Join-Path $baseDir "model"
New-Item -ItemType Directory -Force -Path $modelDir | Out-Null

$cdnBase = "https://cdn.jsdelivr.net/npm/@vladmandic/face-api@1.7.14"

Write-Host "Downloading face-api.js..."
Invoke-WebRequest -Uri "$cdnBase/dist/face-api.js" -OutFile (Join-Path $baseDir "face-api.js")

$files = @(
  "tiny_face_detector_model-weights_manifest.json",
  "tiny_face_detector_model.bin",
  "face_landmark_68_model-weights_manifest.json",
  "face_landmark_68_model.bin",
  "face_recognition_model-weights_manifest.json",
  "face_recognition_model.bin"
)

foreach ($f in $files) {
  Write-Host "Downloading $f..."
  Invoke-WebRequest -Uri "$cdnBase/model/$f" -OutFile (Join-Path $modelDir $f)
}

Write-Host "Done! Local models saved to $baseDir"
