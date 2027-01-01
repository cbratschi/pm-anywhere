package pm

import "time"

// guestWallClock changes the guest wall time without changing the host
// clock, timer intervals, the monotonic uptime counter or CPU budgets.
type guestWallClock struct {
    delta time.Duration
    zone  *time.Location // Use the host local zone until the guest selects a zone.
}

// at converts a host sample to the guest's virtual wall time.
func (clock guestWallClock) at(now time.Time) time.Time {
    if clock.zone != nil {
        now = now.In(clock.zone)
    }

    return now.Add(clock.delta)
}

// dosSetDateTime checks the packed DATETIME calendar before publishing
// a private clock adjustment. OS/2 expresses offsets in minutes west of UTC.
func (m *Machine) dosSetDateTime(p params) int {
    const (
        hours = iota
        minutes
        seconds
        hundredths
        day
        month
        year           // USHORT followed by a signed timezone and UCHAR weekday.
        zone           = year + wordBytes
        weekday        = zone + wordBytes
        dateTimeBytes  = weekday + 1
        firstYear      = 1980 // OS/2 clock calendar, distinct from the seven-bit file date.
        lastYear       = 2079
        unknownZone    = -1                           // Leave the current guest zone unchanged.
        zoneLimit      = 24 * time.Hour / time.Minute // Exclude offsets spanning an entire day.
        ticksPerSecond = 100                          // DATETIME.hundredths
    )

    if !m.guestBuffer(p[0], dateTimeBytes, readAccess) {
        return rcInvalidAddress
    }

    data := m.read(p[0], dateTimeBytes)
    y := int(le.Uint16(data[year:]))
    west := int(int16(le.Uint16(data[zone:])))
    now := time.Now()
    location := m.wallClock.at(now).Location()

    if y < firstYear || y > lastYear || west <= -int(zoneLimit) || west >= int(zoneLimit) ||
        data[hundredths] >= ticksPerSecond {
        return rcTimerDateTime
    }

    if west != unknownZone {
        location = time.FixedZone("", -west * int(time.Minute / time.Second))
    }

    target := time.Date(
        y,
        time.Month(data[month]),
        int(data[day]),
        int(data[hours]),
        int(data[minutes]),
        int(data[seconds]),
        int(data[hundredths]) * int(time.Second / ticksPerSecond),
        location,
    )

    //reject calendar fields that time.Date would silently normalize
    if target.Year() != y || byte(target.Month()) != data[month] || byte(target.Day()) != data[day] ||
        byte(target.Hour()) != data[hours] || byte(target.Minute()) != data[minutes] ||
        byte(target.Second()) != data[seconds] || byte(target.Weekday()) != data[weekday] {
        return rcTimerDateTime
    }

    m.wallClock = guestWallClock{delta: target.Sub(now), zone: location}

    if m.guestBuffer(gis, dwordBytes, readAccess) {
        m.writeGlobalInfo(target, m.uptimeMS(now))
    }

    return rcOK
}
