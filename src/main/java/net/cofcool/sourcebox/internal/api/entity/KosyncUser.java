package net.cofcool.sourcebox.internal.api.entity;

import java.sql.JDBCType;
import java.time.LocalDateTime;
import lombok.Builder;
import net.cofcool.sourcebox.util.TableInfoHelper.Column;
import net.cofcool.sourcebox.util.TableInfoHelper.Entity;
import net.cofcool.sourcebox.util.TableInfoHelper.ID;

@Builder
@Entity(name = "kosync_user")
public record KosyncUser(
    @ID
    @Column(name = "username", type = JDBCType.VARCHAR, length = 100)
    String username,
    @Column(name = "password_hash", type = JDBCType.VARCHAR, length = 200)
    String passwordHash,
    @Column(name = "password_salt", type = JDBCType.VARCHAR, length = 64)
    String passwordSalt,
    @Column(name = "create_time", type = JDBCType.TIMESTAMP)
    LocalDateTime createTime
) {
}
