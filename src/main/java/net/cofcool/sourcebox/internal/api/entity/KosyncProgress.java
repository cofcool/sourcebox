package net.cofcool.sourcebox.internal.api.entity;

import java.sql.JDBCType;
import java.time.LocalDateTime;
import lombok.Builder;
import net.cofcool.sourcebox.util.TableInfoHelper.Column;
import net.cofcool.sourcebox.util.TableInfoHelper.Entity;
import net.cofcool.sourcebox.util.TableInfoHelper.ID;

@Builder
@Entity(name = "kosync_progress")
public record KosyncProgress(
    @ID
    @Column(name = "id", type = JDBCType.VARCHAR, length = 300)
    String id,
    @Column(name = "username", type = JDBCType.VARCHAR, length = 100)
    String username,
    @Column(name = "document", type = JDBCType.VARCHAR, length = 200)
    String document,
    @Column(name = "progress", type = JDBCType.VARCHAR, length = 4000)
    String progress,
    @Column(name = "percentage", type = JDBCType.DOUBLE)
    double percentage,
    @Column(name = "device", type = JDBCType.VARCHAR, length = 200)
    String device,
    @Column(name = "device_id", type = JDBCType.VARCHAR, length = 200)
    String deviceId,
    @Column(name = "progress_timestamp", type = JDBCType.BIGINT)
    long progressTimestamp,
    @Column(name = "update_time", type = JDBCType.TIMESTAMP)
    LocalDateTime updateTime
) {
}
