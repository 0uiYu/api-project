# Local development only. Invoke manually, never during startup or migration.
$ErrorActionPreference = 'Stop'
function Run-Docker {
    & docker @args
    if ($LASTEXITCODE -ne 0) { throw "Docker failed: $($args[0])" }
}
function Read-Container([string]$Name) {
    $raw = Run-Docker inspect $Name
    return ($raw | ConvertFrom-Json)[0]
}
$app = Read-Container 'new-api-dev'
$project = $app.Config.Labels.'com.docker.compose.project'
if (!$app.State.Running -or !$project -or $app.Config.Labels.'com.docker.compose.service' -ne 'new-api' -or
    ($app.Config.Env -match '^LOG_SQL_DSN=.+')) { throw 'Expected running local dev app with shared logs' }
$dsn = @($app.Config.Env -match '^SQL_DSN=')
if ($dsn.Count -ne 1) { throw 'Unknown database configuration' }
$mysql = $dsn[0] -match '^SQL_DSN=api:[^@]+@tcp\(mysql:3306\)/new-api(\?|$)'
if ($mysql) {
    $service = 'mysql'
} elseif ($dsn[0] -match '^SQL_DSN=postgres(ql)?://root:[^@]+@postgres(:5432)?/new-api(\?|$)') {
    $service = 'postgres'
} else { throw 'Unsupported development database' }
$ids = @(Run-Docker ps -q --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.service=$service")
if ($ids.Count -ne 1) { throw 'Expected exactly one running database' }
$db = Read-Container $ids[0]
$shared = @($app.NetworkSettings.Networks.PSObject.Properties.Name | Where-Object {
    $db.NetworkSettings.Networks.PSObject.Properties.Name -contains $_
})
if (!$shared.Count) { throw 'No shared application network' }
$id = $db.Id
Write-Host "Clearing usage on active dev database: $service"
$sql = @'
BEGIN;
SELECT COUNT(*) AS usage_and_refund_logs FROM logs WHERE type IN (2,6);
SELECT COUNT(*) AS usage_rollups FROM quota_data;
DELETE FROM logs WHERE type IN (2,6);
DELETE FROM quota_data;
SELECT COUNT(*) AS remaining_logs FROM logs WHERE type IN (2,6);
SELECT COUNT(*) AS remaining_rollups FROM quota_data;
COMMIT;
'@
Run-Docker stop -t 90 $app.Id | Out-Null
try {
    if ($mysql) {
        $engine = 'MYSQL_PWD=$MYSQL_PASSWORD mysql -N -uapi new-api'
        $checks = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('logs','quota_data') AND engine='InnoDB';"
        $count = $checks | & docker exec -i $id sh -ec $engine
        if ($LASTEXITCODE -ne 0 -or $count -ne '2') { throw 'Expected two InnoDB tables' }
        $sql | & docker exec -i $id sh -ec 'MYSQL_PWD=$MYSQL_PASSWORD mysql -uapi new-api'
    } else {
        $sql | & docker exec -i $id psql -X -v ON_ERROR_STOP=1 -U root -d new-api
    }
    if ($LASTEXITCODE -ne 0) { throw 'Cleanup failed. Check the database state.' }
    Write-Host 'Cleanup committed.'
} finally {
    Run-Docker start $app.Id | Out-Null
}
