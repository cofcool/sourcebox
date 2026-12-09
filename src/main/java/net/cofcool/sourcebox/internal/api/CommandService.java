package net.cofcool.sourcebox.internal.api;

import com.fasterxml.jackson.annotation.JsonFormat;
import io.vertx.core.Future;
import io.vertx.core.Vertx;
import lombok.CustomLog;
import net.cofcool.sourcebox.internal.api.entity.CommandRecord;
import net.cofcool.sourcebox.util.*;
import org.apache.commons.io.FileUtils;
import org.apache.commons.lang3.StringUtils;
import org.apache.commons.lang3.Strings;

import java.io.File;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.time.LocalDateTime;
import java.util.*;
import java.util.stream.Collectors;

@CustomLog
public class CommandService {

    private final SqlRepository<CommandRecord> repository;
    private final LuceneSearchService searchService;

    public CommandService(Vertx vertx) {
        repository = RepositoryUtil.getRepository(CommandRecord.class);
        searchService = LuceneSearchService.get(vertx);
    }

    public Future<CommandRecord> save(CommandRecord command) {
        return repository.save(command)
            .compose(saved -> searchService.indexCommand(saved).map(saved));
    }

    public Future<CommandRecord> enter(String id) {
        return repository.find(id)
            .compose(c -> repository.save(c.incrementFrequency()));
    }

    public Future<CommandRecord> save(String command) {
        String alias = null;
        var tags = new ArrayList<String>();

        var split = command.split(" ");
        int sIdx = 0;
        int eIdx = -1;
        for (int i = 0; i < split.length; i++) {
            var s = split[i];
            if (s.startsWith("@")) {
                alias = s;
                sIdx = 1;
            }
            if (s.startsWith("#")) {
                if (eIdx < 0) {
                    eIdx = i;
                }
                tags.add(s);
            }
        }
        if (eIdx < 0) {
            eIdx = split.length;
        }

        return repository.save(
            CommandRecord.builder()
                .cmd(String.join(" ", Arrays.copyOfRange(split, sIdx, eIdx)))
                .frequency(0).alias(alias).tags(tags).build()
        ).compose(saved -> searchService.indexCommand(saved).map(saved));
    }

    public Future<List<CommandRecord>> findByCmd(String cmd) {
        return repository.find(
            QueryBuilder
                .builder()
                .from(CommandRecord.class)
                .select()
                .limit(6)
                .orderBy("frequency desc")
                .and("cmd like '%" + cmd + "%'")
        );
    }

    public Future<List<CommandRecord>> search(String query) {
        if (StringUtils.isBlank(query) || Strings.CI.equals(query.trim(), "ALL")) {
            return find((String) null);
        }
        return searchService.search(query, "command", null)
            .map(results -> results.stream()
                .map(LuceneSearchService.SearchResult::data)
                .filter(CommandRecord.class::isInstance)
                .map(CommandRecord.class::cast)
                .toList());
    }

    public Future<List<CommandRecord>> find(CommandRecord record) {
        return repository.find(record);
    }

    public Future<List<CommandRecord>> find() {
        return repository.find();
    }

    public Future<List<CommandRecord>> findUpdatedSince(LocalDateTime updateTime) {
        return repository.find(
            QueryBuilder.builder().select().from(CommandRecord.class).and("update_time >= ?", updateTime)
        );
    }

    public Future<List<CommandRecord>> find(String aliasTags) {
        var builder = QueryBuilder.builder().select().from(CommandRecord.class)
            .orderBy("create_time desc").limit(50);

        return find(builder, aliasTags);
    }

    private Future<List<CommandRecord>> find(QueryBuilder builder, String aliasTags) {
        if (aliasTags != null && !"ALL".equals(aliasTags)) {
            for (String s : aliasTags.split(" ")) {
                if (s.startsWith("@")) {
                    builder.and("alias=?", s);
                } else if (s.startsWith("#")) {
                    builder.and("? in (unnest(tags))", s);
                } else {
                    builder.and("id=?", Utils.md5(s));
                }
            }
        }

        return repository.find(builder);
    }

    public Future<Boolean> delete(String alias) {
        return repository.delete(alias)
            .compose(deleted -> searchService.delete("command", alias).map(deleted));
    }

    public Future<?> importHis(ImportParam param) {
        return Future.join(
                new HistoryReader(param)
                    .readCommands()
                    .stream()
                    .filter(s -> !s.isBlank())
                    .map(s -> {
                        if (s.startsWith("{") && s.endsWith("}")) {
                            return JsonUtil.toPojo(s, CommandRecord.class);
                        } else {
                            return CommandRecord.builder()
                                .cmd(s).frequency(0).tags(List.of("#his", "#" + param.tag))
                                .remark("his").build();
                        }
                    })
                    .map(c ->
                        repository.find(c.id()).compose(
                            i -> Future.succeededFuture(),
                            i ->
                                save(c).onFailure(e -> log.error("Save error when import his", e))
                        )
                    )
                    .toList()
            )
            .onFailure(e -> log.error("Import history error", e))
            .onSuccess(r -> log.info("Import history ok"));
    }

    public Future<List<String>> exportHis() {
        return repository
            .find()
            .compose(a ->
                Future.succeededFuture(
                    a.stream().map(JsonUtil::toJson).toList()
                )
            );
    }

    public record Command(
        String id,
        String cmd,
        String alias,
        List<String> tags,
        @JsonFormat(pattern = "yyyy-MM-dd HH:mm:ss")
        LocalDateTime cTime
    ) {}

    private record HistoryReader(ImportParam param) {

        public List<String> readCommands() {
            Set<String> uniqueCommands = new LinkedHashSet<>();
            for (String line : StringUtils.split(param.data, "\n")) {
                var a = switch (param.shell) {
                    case "zsh" -> {
                        int semicolonIndex = line.indexOf(';');
                        if (semicolonIndex != -1 && semicolonIndex + 1 < line.length()) {
                            yield line.substring(semicolonIndex + 1);
                        } else {
                            yield line;
                        }
                    }
                    default -> line;
                };
                uniqueCommands.add(a.trim());
            }
            log.info("Start save {0} history records", uniqueCommands.size());
            return new ArrayList<>(uniqueCommands);
        }
    }

    public record ImportParam(
        String shell,
        String data,
        String tag
    ){}
}
