package net.cofcool.sourcebox.internal.api.entity;

import com.fasterxml.jackson.annotation.JsonFormat;
import io.vertx.sqlclient.Row;
import lombok.Builder;
import net.cofcool.sourcebox.util.TableInfoHelper.Column;
import net.cofcool.sourcebox.util.TableInfoHelper.DefaultMapper;
import net.cofcool.sourcebox.util.TableInfoHelper.Entity;
import net.cofcool.sourcebox.util.TableInfoHelper.ID;

import java.sql.JDBCType;
import java.time.LocalDateTime;
import java.util.UUID;

@Builder
@Entity(name = "note")
public record Note(
    @ID
    @Column(name = "id", type = JDBCType.VARCHAR, length = 64)
    String id,
    @Column(name = "content", type = JDBCType.VARCHAR, length = 5000)
    String content,
    @JsonFormat(pattern = "yyyy-MM-dd HH:mm:ss")
    @Column(name = "date", type = JDBCType.TIMESTAMP)
    LocalDateTime date,
    @Column(name = "state", type = JDBCType.VARCHAR, length = 15)
    String state,
    @JsonFormat(pattern = "yyyy-MM-dd HH:mm:ss")
    @Column(name = "update_time", type = JDBCType.TIMESTAMP)
    LocalDateTime updateTime
) {

    public static Note init(String content) {
        var now = LocalDateTime.now();
        return new Note(UUID.randomUUID().toString(), content, now, NoteState.NORMAL.name(), now);
    }

    public Note(String id) {
        this(id, null, null, null, null);
    }

    public Note(String id, String content, LocalDateTime date, String state) {
        this(id, content, date, state, null);
    }

    @DefaultMapper
    public static Note of(Row row) {
        return new Note(
            row.getString("ID"),
            row.getString("CONTENT"),
            row.getLocalDateTime("DATE"),
            row.getString("STATE"),
            row.getLocalDateTime("UPDATE_TIME")
        );
    }

    public enum NoteState {
        NORMAL, DELETE_FLAG, MEMORY
    }
}
