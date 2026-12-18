<#
.SYNOPSIS
    E2E Test Cycle: Puskesmas Outpatient Workflow + Real-Time SSE Notification
.DESCRIPTION
    Memvalidasi health & Swagger UI pada 4 microservice, login 5 role + multi-tenant,
    negative RBAC/BOLA cases, siklus klinis lengkap (visits -> TTV -> diagnosis ->
    prescription -> dispense), serta verifikasi event SSE real-time & isolasi tenant.
#>

$ErrorActionPreference = 'Stop'

$AuthBase   = 'http://localhost:8083'
$MasterBase = 'http://localhost:8081'
$MedBase    = 'http://localhost:8082'
$NotifBase  = 'http://localhost:8084'

$TenantBGR = '11111111-1111-1111-1111-111111111101'
$TenantDPK = '11111111-1111-1111-1111-111111111102'
$ClinicBGR = '33333333-3333-3333-3333-333333333301' # POLI-UMUM
$DoctorBGR = '44444444-4444-4444-4444-444444444401' # dr. Ahmad Fauzi

function Assert-True {
    param([bool]$Condition, [string]$Message)
    if (-not $Condition) {
        throw "ASSERTION FAILED: $Message"
    }
    Write-Host "[PASS] $Message" -ForegroundColor Green
}

function Invoke-Api {
    param(
        [string]$Method,
        [string]$Url,
        [string]$Token = '',
        [hashtable]$ExtraHeaders = @{},
        [object]$Body = $null
    )
    $headers = @{}
    if ($Token) { $headers['Authorization'] = "Bearer $Token" }
    foreach ($k in $ExtraHeaders.Keys) { $headers[$k] = $ExtraHeaders[$k] }

    $params = @{
        Uri         = $Url
        Method      = $Method
        Headers     = $headers
        ContentType = 'application/json'
    }
    if ($null -ne $Body) {
        $params['Body'] = ($Body | ConvertTo-Json -Depth 10 -Compress)
    }
    return Invoke-RestMethod @params
}

function Get-HttpErrorStatus {
    param([scriptblock]$Action)
    try {
        & $Action | Out-Null
        return 200
    } catch {
        if ($_.Exception.Response) {
            return [int]$_.Exception.Response.StatusCode
        }
        throw
    }
}

function Start-SSESubscriberJob {
    param(
        [string]$Url,
        [string]$Token,
        [string]$StopFlagPath,
        [int]$MaxSeconds = 20
    )
    return Start-Job -ScriptBlock {
        param($u, $tok, $flag, $maxSec)
        Add-Type -AssemblyName System.Net.Http
        $client = New-Object System.Net.Http.HttpClient
        $client.Timeout = [TimeSpan]::FromSeconds($maxSec + 5)
        $req = New-Object System.Net.Http.HttpRequestMessage([System.Net.Http.HttpMethod]::Get, $u)
        $req.Headers.Authorization = New-Object System.Net.Http.Headers.AuthenticationHeaderValue('Bearer', $tok)

        $cts = New-Object System.Threading.CancellationTokenSource([TimeSpan]::FromSeconds($maxSec))
        $resp = $client.SendAsync($req, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead, $cts.Token).Result
        $stream = $resp.Content.ReadAsStreamAsync().Result
        $reader = New-Object System.IO.StreamReader($stream)

        $events = @()
        $currentEvent = $null
        $connectedLine = $null
        $sw = [System.Diagnostics.Stopwatch]::StartNew()

        $readTask = $reader.ReadLineAsync()
        while ($sw.Elapsed.TotalSeconds -lt $maxSec) {
            if (-not $readTask.Wait(250)) {
                if ((Test-Path $flag) -and ($sw.Elapsed.TotalMilliseconds -gt 800)) {
                    break
                }
                continue
            }

            $line = $readTask.Result
            if ($null -eq $line) { break }
            if ($line.StartsWith(': connected')) {
                $connectedLine = $line
            } elseif ($line.StartsWith('event: ')) {
                $currentEvent = $line.Substring(7).Trim()
            } elseif ($line.StartsWith('data: ')) {
                $jsonText = $line.Substring(6).Trim()
                $events += [PSCustomObject]@{
                    event = $currentEvent
                    data  = ($jsonText | ConvertFrom-Json)
                }
                $currentEvent = $null
            }
            $readTask = $reader.ReadLineAsync()
        }

        $client.Dispose()
        return [PSCustomObject]@{
            connected = $connectedLine
            events    = $events
        }
    } -ArgumentList $Url, $Token, $StopFlagPath, $MaxSeconds
}

Write-Host "`n=== 1. Health & Swagger UI Check (4 Microservices) ===" -ForegroundColor Cyan
foreach ($svc in @(
    @{ Name = 'auth-srv';         Base = $AuthBase },
    @{ Name = 'master-srv';       Base = $MasterBase },
    @{ Name = 'medical-srv';      Base = $MedBase },
    @{ Name = 'notification-srv'; Base = $NotifBase }
)) {
    $h = Invoke-RestMethod -Uri "$($svc.Base)/api/v1/health" -Method Get
    Assert-True ($h.success -eq $true -and $h.data.status -eq 'UP') "$($svc.Name) /api/v1/health UP"

    $swResp = Invoke-WebRequest -Uri "$($svc.Base)/swagger/index.html" -UseBasicParsing
    Assert-True ($swResp.StatusCode -eq 200) "$($svc.Name) /swagger/index.html returns 200"
}

Write-Host "`n=== 2. Login 5 Role (PKM-BGR-01) & Cross-Tenant (PKM-DPK-01) ===" -ForegroundColor Cyan
$tokens = @{}
foreach ($u in @('admin_bgr', 'reg_bgr', 'nurse_bgr', 'doc_bgr', 'pharm_bgr', 'doc_dpk')) {
    $login = Invoke-Api -Method Post -Url "$AuthBase/api/v1/auth/login" -Body @{
        username = $u
        password = 'Password123!'
    }
    Assert-True ($login.success -eq $true -and [string]::IsNullOrEmpty($login.data.access_token) -eq $false) "Login $u ($($login.data.role))"
    $tokens[$u] = $login.data.access_token
}

Write-Host "`n=== 3. Negative Security & RBAC Checks ===" -ForegroundColor Cyan
$bflaStatus = Get-HttpErrorStatus {
    Invoke-Api -Method Post -Url "$NotifBase/api/v1/notifications/publish" -Token $tokens['nurse_bgr'] -Body @{
        event_type = 'SYSTEM_ANNOUNCEMENT'
        message    = 'Should fail for NURSE'
    }
}
Assert-True ($bflaStatus -eq 403) "BFLA: NURSE calling POST /notifications/publish rejected with 403"

$bolaStatus = Get-HttpErrorStatus {
    Invoke-Api -Method Get -Url "$MasterBase/api/v1/patients" -Token $tokens['reg_bgr'] -ExtraHeaders @{ 'X-Tenant-ID' = $TenantDPK }
}
Assert-True ($bolaStatus -eq 403) "BOLA: Cross-tenant X-Tenant-ID rejected with 403"

Write-Host "`n=== 4. Start Dual-Tenant SSE Subscribers ===" -ForegroundColor Cyan
$stopFlag = Join-Path $env:TEMP ("puskesmas_sse_stop_" + [Guid]::NewGuid().ToString('N') + ".flag")
if (Test-Path $stopFlag) { Remove-Item $stopFlag -Force }

$jobBGR = Start-SSESubscriberJob -Url "$NotifBase/api/v1/notifications/stream" -Token $tokens['reg_bgr'] -StopFlagPath $stopFlag -MaxSeconds 20
$jobDPK = Start-SSESubscriberJob -Url "$NotifBase/api/v1/notifications/stream" -Token $tokens['doc_dpk'] -StopFlagPath $stopFlag -MaxSeconds 20
Start-Sleep -Seconds 1

try {
    Write-Host "`n=== 5. Execute Full Puskesmas Clinical Cycle (PKM-BGR-01) ===" -ForegroundColor Cyan

    # Generate unique 16-digit NIK so test is repeatable
    $suffix = (Get-Date -Format 'HHmmssfff')
    $uniqueNIK = "3201010$suffix"
    if ($uniqueNIK.Length -gt 16) { $uniqueNIK = $uniqueNIK.Substring(0, 16) }
    $uniqueNIK = $uniqueNIK.PadRight(16, '0')

    $patientResp = Invoke-Api -Method Post -Url "$MasterBase/api/v1/patients" -Token $tokens['reg_bgr'] -Body @{
        nik        = $uniqueNIK
        full_name  = "Pasien E2E SSE $suffix"
        birth_date = '1992-05-14'
        gender     = 'L'
        phone      = '081234567890'
        address    = 'Jl. Pajajaran No. 10, Bogor'
    }
    $patientID = $patientResp.data.id
    Assert-True ([string]::IsNullOrEmpty($patientID) -eq $false) "1) Patient created ($patientID)"

    # Stage 1: Visit Registration -> QUEUE_CREATED
    $visitDate = (Get-Date -Format 'yyyy-MM-dd')
    $visitResp = Invoke-Api -Method Post -Url "$MedBase/api/v1/visits" -Token $tokens['reg_bgr'] -Body @{
        patient_id = $patientID
        clinic_id  = $ClinicBGR
        doctor_id  = $DoctorBGR
        visit_date = $visitDate
    }
    $visitID = $visitResp.data.id
    $queueCode = $visitResp.data.queue.queue_code
    Assert-True ($visitResp.data.status -eq 'REGISTERED' -and $visitResp.data.queue.status -eq 'WAITING' -and [string]::IsNullOrEmpty($queueCode) -eq $false) "2) Visit registered ($visitID, queue=$queueCode, visit=$($visitResp.data.status), queue_status=$($visitResp.data.queue.status))"

    # Stage 2: Vital Signs (NURSE) -> TTV_RECORDED
    $ttvResp = Invoke-Api -Method Post -Url "$MedBase/api/v1/visits/$visitID/vital-signs" -Token $tokens['nurse_bgr'] -Body @{
        chief_complaint = 'Demam dan batuk sejak 2 hari'
        systolic_bp     = 120
        diastolic_bp    = 80
        temperature_c   = 38.2
        weight_kg       = 65.0
        height_cm       = 170.0
    }
    Assert-True ($ttvResp.success -eq $true) "3) Vital signs recorded (NURSE)"

    # Stage 3: Diagnosis (DOCTOR) -> DIAGNOSIS_CREATED
    $diagResp = Invoke-Api -Method Post -Url "$MedBase/api/v1/visits/$visitID/diagnoses" -Token $tokens['doc_bgr'] -Body @{
        doctor_id       = $DoctorBGR
        anamnesis       = 'Demam 2 hari disertai batuk kering'
        icd10_code      = 'J06.9'
        diagnosis_notes = 'Acute upper respiratory infection, unspecified'
        action_plan     = 'Istirahat cukup dan minum air putih'
    }
    Assert-True ($diagResp.success -eq $true) "4) Diagnosis recorded (DOCTOR, J06.9)"

    # Stage 4: Prescription (DOCTOR) -> PRESCRIPTION_ISSUED
    $prescResp = Invoke-Api -Method Post -Url "$MedBase/api/v1/visits/$visitID/prescriptions" -Token $tokens['doc_bgr'] -Body @{
        doctor_id = $DoctorBGR
        notes     = 'Diminum sesudah makan'
        items     = @(
            @{
                medicine_name = 'Paracetamol 500mg'
                dosage        = '500mg'
                frequency     = '3x1'
                quantity      = 10
                instructions  = 'Bila demam'
            }
        )
    }
    Assert-True ($prescResp.success -eq $true) "5) Prescription issued (DOCTOR)"

    # Stage 5: Dispense (PHARMACIST) -> PRESCRIPTION_DISPENSED
    $dispResp = Invoke-Api -Method Post -Url "$MedBase/api/v1/visits/$visitID/prescriptions/dispense" -Token $tokens['pharm_bgr']
    Assert-True ($dispResp.success -eq $true) "6) Prescription dispensed (PHARMACIST)"

    # Verify Visit final state
    $visitDetail = Invoke-Api -Method Get -Url "$MedBase/api/v1/visits/$visitID" -Token $tokens['admin_bgr']
    Assert-True ($visitDetail.data.status -eq 'COMPLETED') "7) Visit final status is COMPLETED"

    # Stage 6: Manual Admin Publish -> SYSTEM_ANNOUNCEMENT
    $pubResp = Invoke-Api -Method Post -Url "$NotifBase/api/v1/notifications/publish" -Token $tokens['admin_bgr'] -Body @{
        event_type = 'SYSTEM_ANNOUNCEMENT'
        message    = 'E2E cycle selesai'
    }
    Assert-True ($pubResp.success -eq $true -and $pubResp.data.delivered_subscribers -ge 1) "8) Manual ADMIN publish delivered_subscribers=$($pubResp.data.delivered_subscribers)"

    # Allow SSE buffers to flush, then signal stop
    Start-Sleep -Seconds 1
    New-Item -ItemType File -Path $stopFlag -Force | Out-Null

    $resBGR = Receive-Job -Job $jobBGR -Wait -AutoRemoveJob
    $resDPK = Receive-Job -Job $jobDPK -Wait -AutoRemoveJob
} finally {
    Remove-Job -Job $jobBGR, $jobDPK -Force -ErrorAction SilentlyContinue
    if (Test-Path $stopFlag) { Remove-Item $stopFlag -Force -ErrorAction SilentlyContinue }
}

Write-Host "`n=== 6. Verify SSE Events & Tenant Isolation ===" -ForegroundColor Cyan
Assert-True ($resBGR.connected -eq ": connected tenant=$TenantBGR") "SSE PKM-BGR-01 connected header verified"
Assert-True ($resDPK.connected -eq ": connected tenant=$TenantDPK") "SSE PKM-DPK-01 connected header verified"

$expectedOrder = @(
    'QUEUE_CREATED',
    'TTV_RECORDED',
    'DIAGNOSIS_CREATED',
    'PRESCRIPTION_ISSUED',
    'PRESCRIPTION_DISPENSED',
    'SYSTEM_ANNOUNCEMENT'
)

$receivedTypes = @($resBGR.events | ForEach-Object { $_.event })
Write-Host ("PKM-BGR-01 received events ({0}): {1}" -f $receivedTypes.Count, ($receivedTypes -join ' -> '))
Assert-True ($receivedTypes.Count -eq $expectedOrder.Count) "PKM-BGR-01 received exactly $($expectedOrder.Count) SSE events"

for ($i = 0; $i -lt $expectedOrder.Count; $i++) {
    Assert-True ($receivedTypes[$i] -eq $expectedOrder[$i]) "Event #$($i+1) is $($expectedOrder[$i])"
    Assert-True ($resBGR.events[$i].data.tenant_id -eq $TenantBGR) "Event #$($i+1) tenant_id matches PKM-BGR-01"
}

$dpkCount = @($resDPK.events).Count
Assert-True ($dpkCount -eq 0) "Tenant Isolation: PKM-DPK-01 received 0 events from PKM-BGR-01 (got $dpkCount)"

Write-Host "`n=== 7. Verify Audit Logs ===" -ForegroundColor Cyan
$auditResp = Invoke-Api -Method Get -Url "$AuthBase/api/v1/audit-logs?page=1&limit=10" -Token $tokens['admin_bgr']
Assert-True ($auditResp.success -eq $true -and $auditResp.meta.total -ge 5) "Audit logs recorded (total=$($auditResp.meta.total))"

Write-Host "`nALL E2E WORKFLOW & SSE NOTIFICATION CHECKS PASSED!" -ForegroundColor Green
