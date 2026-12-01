package net.cofcool.sourcebox.data

data class TimerRuleSettings(
    val workMinutes: Int,
    val breakMinutes: Int
)

fun parseTimerRule(remark: String?): TimerRuleSettings? {
    val values = remark.orEmpty()
        .split(';')
        .mapNotNull { item ->
            val separator = item.indexOf(':')
            if (separator <= 0) {
                null
            } else {
                item.substring(0, separator).trim() to item.substring(separator + 1).trim()
            }
        }
        .toMap()
    val workMinutes = values["work"]?.toIntOrNull() ?: return null
    val breakMinutes = values["break"]?.toIntOrNull() ?: return null
    if (workMinutes !in 1..240 || breakMinutes !in 1..240) return null
    return TimerRuleSettings(workMinutes, breakMinutes)
}

fun timerRuleRemark(settings: TimerRuleSettings): String =
    "work:${settings.workMinutes};break:${settings.breakMinutes}"

fun ActionRecord.isTimerRule(): Boolean =
    type == "timer" && parseTimerRule(remark) != null
