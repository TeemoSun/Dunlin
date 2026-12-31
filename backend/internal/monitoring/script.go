package monitoring

import (
	"strconv"
	"strings"
)

// scriptTemplate is the POSIX shell script run on the monitored host via
// `ssh` exec ("sh" reading this script from stdin). It only needs /proc, /sys
// and basic POSIX utilities (awk, sort, df, sed, grep, wc). It is NOT
// bash-specific and is intended to work on BusyBox/ash systems (NAS, routers).
//
// The script prints sections delimited by "DUNLIN-MON BEGIN <name>" /
// "DUNLIN-MON END <name>". Missing files or sensors simply omit lines so the
// parser stores NULL. The sampling window (@WINDOW@ seconds) is used for the
// CPU, block-device I/O, network and per-process CPU deltas: two snapshots are
// taken at the start and end of the window, so every rate describes the same
// interval as the sample.
const scriptTemplate = `PATH=/usr/bin:/bin:/usr/sbin:/sbin
LC_ALL=C
export PATH LC_ALL
W=@WINDOW@
TOPN=@TOPN@
if [ ! -r /proc/stat ]; then
  echo "DUNLIN-MON BEGIN unsupported"
  echo "1"
  echo "DUNLIN-MON END unsupported"
  exit 0
fi
D=$(mktemp -d 2>/dev/null) || D=/tmp/dunlin-mon-$$
mkdir -p "$D" 2>/dev/null || exit 1
trap 'rm -rf "$D"' EXIT 2>/dev/null

snap_net() {
  phys=""
  for d in /sys/class/net/*; do
    [ -d "$d" ] || continue
    n=${d##*/}
    case "$n" in
      lo|docker*|veth*|br-*|virbr*|tun*|tap*|wg*|tailscale*|cni*|cali*|flannel*|kube*|dummy*|zt*) continue ;;
    esac
    # Slaves of a bond/bridge are skipped: the bond/bridge itself is counted.
    [ -e "$d/master" ] && continue
    if [ -e "$d/device" ] || [ -d "$d/bonding" ] || [ -d "$d/bridge" ]; then
      phys="$phys $n"
    fi
  done
  awk -v phys="$phys" 'BEGIN { m=split(phys, a, " "); for (i=1;i<=m;i++) allow[a[i]]=1 }
    NR>2 {
      line=$0; sub(/^[ \t]+/,"",line); i=index(line,":"); if (i==0) next
      name=substr(line,1,i-1); gsub(/[ \t]/,"",name)
      if (!(name in allow)) next
      n=split(substr(line,i+1), f, " ")
      if (n>=9) printf "%s|%s|%s\n", name, f[1], f[9]
    }' /proc/net/dev 2>/dev/null
}

snap_disk() {
  under=""
  for s in /sys/block/*/slaves/*; do
    [ -e "$s" ] || continue
    under="$under ${s##*/}"
  done
  awk -v under="$under" 'BEGIN { n=split(under, a, " "); for (i=1;i<=n;i++) skip[a[i]]=1 }
    $3 !~ /^(loop|ram|zram|fd|sr|dm-)/ && !($3 in skip) {
      printf "%s|%s|%s|%s|%s\n", $3, $4, $6, $8, $10
    }' /proc/diskstats 2>/dev/null
}

snap_procs() {
  for p in /proc/[0-9]*; do
    [ -r "$p/stat" ] || continue
    { read -r stat < "$p/stat"; } 2>/dev/null || continue
    pid=${p#/proc/}
    body=${stat#"$pid ("}
    comm=${body%%)*}
    rest=${body#*) }
    set -- $rest
    utime=${12}
    stime=${13}
    rss=0
    { read -r rss _ < "$p/statm"; } 2>/dev/null || rss=0
    printf '%s|%s|%s|%s\n' "$pid" "$comm" "$((utime+stime))" "$rss"
  done
}

HZ=$(getconf CLK_TCK 2>/dev/null) || HZ=100
case "$HZ" in ''|*[!0-9]*) HZ=100 ;; esac
PAGESIZE=$(getconf PAGESIZE 2>/dev/null) || PAGESIZE=4096
case "$PAGESIZE" in ''|*[!0-9]*) PAGESIZE=4096 ;; esac
memk=$(awk '/^MemTotal:/{print $2}' /proc/meminfo 2>/dev/null)
MEMTOTAL=$((memk * 1024))
cores=$(grep -c '^cpu[0-9]' /proc/stat 2>/dev/null)
case "$cores" in ''|*[!0-9]*) cores=na ;; esac

c1=$(sed -n '1p' /proc/stat 2>/dev/null)
disk1=$(snap_disk)
net1=$(snap_net)
{ echo "@1"; snap_procs; } > "$D/p1"
sleep "$W"
c2=$(sed -n '1p' /proc/stat 2>/dev/null)
disk2=$(snap_disk)
net2=$(snap_net)
{ echo "@2"; snap_procs; } > "$D/p2"

printf 'DUNLIN-MON BEGIN cpu\n'
printf '%s\n@2\n%s\n' "$c1" "$c2" | awk -v w="$W" -v cores="$cores" '
  $0=="@2" { phase=2; next }
  phase!=2 { for (i=2; i<=NF; i++) a[i]=$i; next }
  { total=0; idle=0; io=0
    for (i=2; i<=NF; i++) { d=$i-a[i]; if (d<0) d=0; total+=d; if (i==4) idle=d; if (i==5) io=d }
    seen=1
  }
  END { if (!seen || total<=0) { printf "na|na|%s|%d\n", cores, w*1000; exit }
        busy=total-idle-io; if (busy<0) busy=0
        printf "%.2f|%.2f|%s|%d\n", busy*100/total, io*100/total, cores, w*1000 }'
printf 'DUNLIN-MON END cpu\n'

printf 'DUNLIN-MON BEGIN load\n'
awk '{print $1"|"$2"|"$3}' /proc/loadavg 2>/dev/null
printf 'DUNLIN-MON END load\n'

printf 'DUNLIN-MON BEGIN uptime\n'
awk '{printf "%d\n", $1}' /proc/uptime 2>/dev/null
printf 'DUNLIN-MON END uptime\n'

printf 'DUNLIN-MON BEGIN processes\n'
ls -d /proc/[0-9]* 2>/dev/null | wc -l
printf 'DUNLIN-MON END processes\n'

printf 'DUNLIN-MON BEGIN mem\n'
awk -v total="$MEMTOTAL" '
  /^MemTotal:/ { mt=$2 }
  /^MemAvailable:/ { ma=$2 }
  /^MemFree:/ { mf=$2 }
  /^Buffers:/ { mb=$2 }
  /^Cached:/ { mc=$2 }
  /^SwapTotal:/ { st=$2 }
  /^SwapFree:/ { sf=$2 }
  END {
    if (mt=="") exit
    if (ma=="") ma=mf+mb+mc
    used=mt-ma; if (used<0) used=0
    swu=st-sf; if (swu<0) swu=0
    printf "%.0f|%.0f|%.0f|%.0f|%.0f\n", mt*1024, used*1024, ma*1024, st*1024, swu*1024
  }' /proc/meminfo 2>/dev/null
printf 'DUNLIN-MON END mem\n'

printf 'DUNLIN-MON BEGIN diskcap\n'
T=""
command -v timeout >/dev/null 2>&1 && T="timeout 5"
$T df -P -k 2>/dev/null | awk '
  NR>1 {
    fs=$1
    if (fs !~ /^\/dev\// || fs ~ /\/loop/) next
    if (fs in seen) next
    seen[fs]=1; t+=$2; u+=$3
  }
  END { if (t>0) printf "%.0f|%.0f\n", t*1024, u*1024 }'
printf 'DUNLIN-MON END diskcap\n'

printf 'DUNLIN-MON BEGIN diskio\n'
{ printf '@1\n%s\n@2\n%s\n' "$disk1" "$disk2"; } | awk -F'|' -v w="$W" '
  $1=="@1" { phase=1; next }
  $1=="@2" { phase=2; next }
  phase==1 { r[$1]=$2; sr[$1]=$3; wq[$1]=$4; sw[$1]=$5; next }
  phase==2 {
    if (!($1 in r)) next
    dr=$2-r[$1]; dsr=$3-sr[$1]; dw=$4-wq[$1]; dsw=$5-sw[$1]
    if (dr<0 || dsr<0 || dw<0 || dsw<0) next
    rb+=dsr*512; wb+=dsw*512; ri+=dr; wi+=dw; seen=1
  }
  END { if (!seen) { print "na|na|na|na"; exit }
        printf "%.2f|%.2f|%.2f|%.2f\n", rb/w, wb/w, ri/w, wi/w }'
printf 'DUNLIN-MON END diskio\n'

printf 'DUNLIN-MON BEGIN net\n'
{ printf '@1\n%s\n@2\n%s\n' "$net1" "$net2"; } | awk -F'|' -v w="$W" '
  $1=="@1" { phase=1; next }
  $1=="@2" { phase=2; next }
  phase==1 { rx[$1]=$2; tx[$1]=$3; next }
  phase==2 {
    if (!($1 in rx)) next
    drx=$2-rx[$1]; dtx=$3-tx[$1]
    if (drx<0 || dtx<0) next
    r+=drx; t+=dtx; seen=1
  }
  END { if (!seen) { print "na|na"; exit }
        printf "%.2f|%.2f\n", r/w, t/w }'
printf 'DUNLIN-MON END net\n'

printf 'DUNLIN-MON BEGIN temp\n'
cpu_temp="na"; disk_temp="na"
for h in /sys/class/hwmon/hwmon*; do
  [ -r "$h/name" ] || continue
  name=$(cat "$h/name" 2>/dev/null)
  case "$name" in
    coretemp|k10temp|zenpower|cpu_thermal|soc_thermal|cpu-thermal|acpitz) kind=cpu ;;
    nvme|drivetemp) kind=disk ;;
    *) continue ;;
  esac
  for f in "$h"/temp*_input; do
    [ -r "$f" ] || continue
    v=$(cat "$f" 2>/dev/null)
    case "$v" in ''|*[!0-9-]*) continue ;; esac
    if [ "$kind" = cpu ]; then
      if [ "$cpu_temp" = na ] || [ "$v" -gt "$cpu_temp" ]; then cpu_temp=$v; fi
    else
      if [ "$disk_temp" = na ] || [ "$v" -gt "$disk_temp" ]; then disk_temp=$v; fi
    fi
  done
done
awk -v c="$cpu_temp" -v d="$disk_temp" 'BEGIN {
  if (c=="na" || c=="") c="na"; else c=sprintf("%.2f", c/1000)
  if (d=="na" || d=="") d="na"; else d=sprintf("%.2f", d/1000)
  print c "|" d }'
printf 'DUNLIN-MON END temp\n'

if [ "$TOPN" -gt 0 ] 2>/dev/null; then
  printf 'DUNLIN-MON BEGIN top\n'
  awk -F'|' -v w="$W" -v hz="$HZ" -v pagesize="$PAGESIZE" -v mem="$MEMTOTAL" '
    $1=="@1" { phase=1; next }
    $1=="@2" { phase=2; next }
    phase==1 { prev[$1]=$3; next }
    phase==2 {
      pid=$1
      if (pid !~ /^[0-9]+$/) next
      d=$3-prev[pid]; if (d<0) d=0
      cpu=d/hz/w*100
      rssb=$4*pagesize
      mempct=(mem>0) ? rssb*100/mem : 0
      comm=$2; gsub(/\|/,"/",comm); gsub(/[\r\n]/," ",comm)
      printf "%s|%s|%.2f|%.2f|%.0f\n", pid, comm, cpu, mempct, rssb
    }' "$D/p1" "$D/p2" 2>/dev/null | sort -t'|' -k3,3nr -k4,4nr 2>/dev/null | head -n "$TOPN"
  printf 'DUNLIN-MON END top\n'
fi
exit 0
`

const (
	windowPlaceholder = "@WINDOW@"
	topNPlaceholder   = "@TOPN@"
)

// buildScript returns the remote script for the given sampling window in
// seconds and Top-N limit.
func buildScript(windowSeconds, topN int) string {
	if windowSeconds <= 0 {
		windowSeconds = 1
	}
	if topN < 0 {
		topN = 0
	}
	s := strings.ReplaceAll(scriptTemplate, windowPlaceholder, strconv.Itoa(windowSeconds))
	return strings.ReplaceAll(s, topNPlaceholder, strconv.Itoa(topN))
}
