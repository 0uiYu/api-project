param([switch]$Production, [switch]$FreshTarget, [switch]$ReuseBackend)
if ($Production -and $FreshTarget) { throw 'FreshTarget is for local development only' }
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$file = 'docker-compose.dev.yml'
$app = 'new-api-dev'
$pg = 'new-api-dev-pg'
$key = 'DEV_MYSQL_PASSWORD'
if ($Production) {
    $file = 'docker-compose.yml'
    $app = 'new-api'
    $pg = 'postgres'
    $key = 'MYSQL_PASSWORD'
}
function Invoke-Docker {
    & docker @args
    if ($LASTEXITCODE -ne 0) { throw "Docker operation failed: $($args[0])" }
}
function Invoke-Stack {
    Invoke-Docker compose -p $project -f $file @args
}
$project = (Invoke-Docker inspect $pg | ConvertFrom-Json)[0].Config.Labels.'com.docker.compose.project'
if (!$project -or $project -notmatch '^[a-z0-9][a-z0-9_-]*$') { throw 'Missing source Compose project' }
$old = (Invoke-Docker inspect $app | ConvertFrom-Json)[0]
if ($old.Config.Labels.'com.docker.compose.project' -ne $project -or
    !($old.Config.Env -match '^SQL_DSN=postgres(ql)?://[^/]*@postgres(:5432)?/new-api(\?|$)') -or
    ($old.Config.Env -match '^LOG_SQL_DSN=.+')) {
    throw 'Expected the original PostgreSQL application and a shared log database'
}
if ((Test-Path "Env:$key") -or ((Test-Path .env) -and (Select-String -Quiet -Path .env -Pattern "^\s*(export\s+)?$key\s*="))) {
    throw "Existing $key found. Check the target before migrating."
}
$dir = Join-Path $HOME ("api-db-backups/" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $dir | Out-Null
Write-Host "Private backup directory: $dir"
$secret = [guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N')
Set-Item "Env:$key" $secret
$line = "$key=$secret"
[IO.File]::WriteAllText("$dir/mysql.env", $line)
$marker = 'copy_' + [guid]::NewGuid().ToString('N')
$init = "schema-$marker"
$resume = $false
try {
    if ($Production) {
        $current = Invoke-Docker image inspect -f '{{.Id}}' calciumion/new-api:latest
        if ($current -ne $old.Image) { throw 'Image changed. Verify image before switching.' }
    }
    Invoke-Docker exec $pg pg_isready -U root -d new-api
    Invoke-Stack --profile migration config --quiet
    Invoke-Stack --profile migration build copy-db

    # A failed health check can leave an initialized volume. MySQL only
    # applies MYSQL_PASSWORD during the first initialization.
    $existing = @(Invoke-Stack ps -a -q mysql)
    if ($existing.Count -gt 1) { throw 'Ambiguous MySQL target' }
    if ($FreshTarget) {
        # Never reset accounts or remove the previous MySQL volume.
        if ((Test-Path Env:DEV_MYSQL_VOLUME) -or ((Test-Path .env) -and (Select-String -Quiet -Path .env -Pattern '^\s*(export\s+)?DEV_MYSQL_VOLUME\s*='))) {
            throw 'A target volume is already configured. Check .env before retrying.'
        }
        $env:DEV_MYSQL_VOLUME = "$($project)_dev_mysql_" + [guid]::NewGuid().ToString('N')
        $line += [Environment]::NewLine + "DEV_MYSQL_VOLUME=$env:DEV_MYSQL_VOLUME"
        [IO.File]::WriteAllText("$dir/mysql.env", $line)
        Write-Host "New MySQL volume: $env:DEV_MYSQL_VOLUME"
    } elseif ($existing.Count -eq 1) {
        $target = (Invoke-Docker inspect $existing[0] | ConvertFrom-Json)[0]
        $passwordEntry = @($target.Config.Env | Where-Object { $_ -cmatch '^MYSQL_PASSWORD=[a-f0-9]{64}$' })
        if ($passwordEntry.Count -ne 1) { throw 'Unexpected existing MySQL credentials. No data changed.' }
        $secret = $passwordEntry[0].Substring('MYSQL_PASSWORD='.Length)
        Set-Item "Env:$key" $secret
        $line = "$key=$secret"
        [IO.File]::WriteAllText("$dir/mysql.env", $line)
    }
    Invoke-Stack up -d --wait mysql
    if (!$Production) {
        if ($ReuseBackend) {
            Invoke-Docker image inspect new-api-dev:local | Out-Null
        } else {
            Invoke-Stack build new-api
        }
    }
    Invoke-Stack --profile migration run --rm --no-deps -e "COPY_MARKER=$marker" copy-db prepare
    # No published ports, shared data mount or Redis connection for schema setup.
    $network = (Invoke-Docker inspect $pg | ConvertFrom-Json)[0].NetworkSettings.Networks.PSObject.Properties.Name |
        Where-Object { $_ -like "$($project)_*" } | Select-Object -First 1
    if (!$network) { throw 'Source network missing' }
    $image = if ($Production) { $old.Image } else { 'new-api-dev:local' }
    $priorDSN = $env:SQL_DSN
    $env:SQL_DSN = "api:$secret@tcp(mysql:3306)/new-api?charset=utf8mb4&parseTime=true&loc=UTC"
    try {
        Invoke-Docker run -d --name $init --network $network -e SQL_DSN $image
        $ready = $false
        for ($i=0; $i -lt 90; $i++) {
            Start-Sleep -Seconds 2
            & docker exec $init wget -q -O /dev/null http://localhost:3000/api/status
            if ($LASTEXITCODE -eq 0) { $ready = $true; break }
        }
        if (!$ready) { throw 'Schema initialization failed' }
    } finally {
        $env:SQL_DSN = $priorDSN
        Invoke-Docker rm -f $init
    }
    Invoke-Docker stop -t 90 $app
    $resume = $old.State.Running
    $dump = "/tmp/$marker.dump"
    Invoke-Docker exec $pg pg_dump -U root -d new-api -Fc -f $dump
    Invoke-Docker exec $pg pg_restore -l $dump | Out-Null
    Invoke-Docker cp "$($pg):$dump" "$dir/postgres.dump"
    Invoke-Docker exec $pg rm $dump
    Invoke-Stack --profile migration run --rm --no-deps -e "COPY_MARKER=$marker" copy-db fresh-target
    [IO.File]::AppendAllText((Join-Path $PWD '.env'), [Environment]::NewLine + $line + [Environment]::NewLine)
    $resume = $false
    Invoke-Stack up -d --no-deps --no-build --pull never new-api
    for ($i=0; $i -lt 60; $i++) {
        Start-Sleep -Seconds 2
        & docker exec $app wget -q -O /dev/null http://localhost:3000/api/status
        if ($LASTEXITCODE -eq 0) {
            Write-Host 'MySQL migration verified. PostgreSQL retained.'
            return
        }
    }
    throw 'Data committed. Check new-api startup before allowing traffic.'
} finally {
    if ($resume) { Invoke-Docker start $app }
    if ($FreshTarget -and (Test-Path Env:DEV_MYSQL_VOLUME) -and $line.Contains('DEV_MYSQL_VOLUME=')) {
        Remove-Item Env:DEV_MYSQL_VOLUME
    }
    Remove-Item "Env:$key" -ErrorAction SilentlyContinue
}
