$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$base = "http://localhost:8080"

function Show-Step($title) { Write-Host "`n=== $title ===" -ForegroundColor Cyan }

Show-Step "1. health (public)"
Invoke-RestMethod "$base/health" | ConvertTo-Json -Compress

Show-Step "2. /users без токена -> 401"
try { Invoke-RestMethod "$base/users" } catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "3. login admin"
$admin = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType "application/json; charset=utf-8" `
  -Body (@{ email = "admin@example.com"; password = "admin123" } | ConvertTo-Json)
Write-Host "Роль: $($admin.data.account.role), JWT сегментов: $($admin.data.token.Split('.').Count), CSRF: $($admin.data.csrf_token.Substring(0,12))..."
$adminToken = $admin.data.token

Show-Step "4. невалидный токен -> 401"
try {
  Invoke-RestMethod "$base/users" -Headers @{ Authorization = "Bearer invalid.token.here" }
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "5. регистрация обычного пользователя"
$stamp = [DateTimeOffset]::Now.ToUnixTimeMilliseconds()
$user = Invoke-RestMethod "$base/auth/register" -Method Post -ContentType "application/json; charset=utf-8" `
  -Body (@{ name = "Тестовый Пользователь"; email = "user$stamp@example.com"; password = "secret123" } | ConvertTo-Json)
Write-Host "Роль: $($user.data.account.role)"
$userToken = $user.data.token

Show-Step "6. user читает список -> 200"
$list = Invoke-RestMethod "$base/users?limit=3" -Headers @{ Authorization = "Bearer $userToken" }
Write-Host "Всего записей: $($list.pagination.total), на странице: $($list.data.Count)"

Show-Step "7. user создаёт запись -> 403 (RBAC)"
try {
  Invoke-RestMethod "$base/users" -Method Post -ContentType "application/json; charset=utf-8" `
    -Headers @{ Authorization = "Bearer $userToken" } `
    -Body (@{ name = "Запрещённая"; email = "denied$stamp@example.com"; age = 20 } | ConvertTo-Json)
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "8. admin создаёт запись -> 201"
$created = Invoke-RestMethod "$base/users" -Method Post -ContentType "application/json; charset=utf-8" `
  -Headers @{ Authorization = "Bearer $adminToken" } `
  -Body (@{ name = "Иван Петров"; email = "ivan$stamp@example.com"; age = 30 } | ConvertTo-Json)
Write-Host "Создан id=$($created.data.id) $($created.data.name)"

Show-Step "9. admin /admin/stats"
Invoke-RestMethod "$base/admin/stats" -Headers @{ Authorization = "Bearer $adminToken" } | ConvertTo-Json -Compress

Show-Step "10. user /admin/accounts -> 403"
try {
  Invoke-RestMethod "$base/admin/accounts" -Headers @{ Authorization = "Bearer $userToken" }
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "11. CSRF: cookie-сессия admin"
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$login = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType "application/json; charset=utf-8" `
  -WebSession $session -Body (@{ email = "admin@example.com"; password = "admin123" } | ConvertTo-Json)
$csrf = $login.data.csrf_token
Write-Host "Cookies: $(($session.Cookies.GetCookies($base) | ForEach-Object { "$($_.Name)(HttpOnly=$($_.HttpOnly))" }) -join ', ')"

Show-Step "12. POST с cookie, без X-CSRF-Token -> 403"
try {
  Invoke-RestMethod "$base/users" -Method Post -ContentType "application/json; charset=utf-8" -WebSession $session `
    -Body (@{ name = "CSRF отказ"; email = "csrf1$stamp@example.com"; age = 20 } | ConvertTo-Json)
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "13. POST с cookie + неверный CSRF -> 403"
try {
  Invoke-RestMethod "$base/users" -Method Post -ContentType "application/json; charset=utf-8" -WebSession $session `
    -Headers @{ "X-CSRF-Token" = "forged" } `
    -Body (@{ name = "CSRF отказ"; email = "csrf2$stamp@example.com"; age = 20 } | ConvertTo-Json)
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "14. POST с cookie + верный CSRF -> 201"
$ok = Invoke-RestMethod "$base/users" -Method Post -ContentType "application/json; charset=utf-8" -WebSession $session `
  -Headers @{ "X-CSRF-Token" = $csrf } `
  -Body (@{ name = "CSRF успех"; email = "csrf3$stamp@example.com"; age = 20 } | ConvertTo-Json)
Write-Host "Создан id=$($ok.data.id)"

Show-Step "15. logout и повторный запрос -> 401"
Invoke-RestMethod "$base/auth/logout" -Method Post -WebSession $session -Headers @{ "X-CSRF-Token" = $csrf } | Out-Null
try {
  Invoke-RestMethod "$base/auth/me" -WebSession $session
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "16. logout по Bearer и повторный запрос -> 401"
Invoke-RestMethod "$base/auth/logout" -Method Post -Headers @{ Authorization = "Bearer $adminToken" } | Out-Null
try {
  Invoke-RestMethod "$base/users" -Headers @{ Authorization = "Bearer $adminToken" }
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}

Show-Step "17. две сессии admin и список /auth/sessions"
$s1 = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType "application/json; charset=utf-8" `
  -Body (@{ email = "admin@example.com"; password = "admin123" } | ConvertTo-Json)
$s2 = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType "application/json; charset=utf-8" `
  -Body (@{ email = "admin@example.com"; password = "admin123" } | ConvertTo-Json)
$sessions = Invoke-RestMethod "$base/auth/sessions" -Headers @{ Authorization = "Bearer $($s2.data.token)" }
$currentCount = @($sessions.data | Where-Object { $_.current -eq $true }).Count
Write-Host "Всего сессий: $($sessions.data.Count), текущих: $currentCount"

Show-Step "18. отзыв остальных сессий -> первая перестаёт работать"
$revoked = Invoke-RestMethod "$base/auth/sessions" -Method Delete `
  -Headers @{ Authorization = "Bearer $($s2.data.token)" }
Write-Host "Отозвано: $($revoked.data.revoked)"
try {
  Invoke-RestMethod "$base/auth/me" -Headers @{ Authorization = "Bearer $($s1.data.token)" }
} catch {
  Write-Host "HTTP $([int]$_.Exception.Response.StatusCode): $($_.ErrorDetails.Message)"
}
Invoke-RestMethod "$base/auth/me" -Headers @{ Authorization = "Bearer $($s2.data.token)" } | Out-Null
Write-Host "Текущая сессия по-прежнему активна."
