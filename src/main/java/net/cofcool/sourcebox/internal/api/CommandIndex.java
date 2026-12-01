package net.cofcool.sourcebox.internal.api;

import io.vertx.core.Future;
import io.vertx.core.MultiMap;
import io.vertx.core.Vertx;
import io.vertx.ext.web.Router;
import lombok.CustomLog;
import net.cofcool.sourcebox.App;
import net.cofcool.sourcebox.internal.api.CommandService.ImportParam;
import net.cofcool.sourcebox.internal.api.entity.CommandRecord;
import net.cofcool.sourcebox.util.VertxUtils;

import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
@CustomLog
public class CommandIndex {

    public static Router buildRouter(Vertx vertx) {
        var commandService = new CommandService(
            vertx,
            App.globalCfgDir("commands.json"),
            App.globalCfgDir("alias")
        );
        var router = VertxUtils.createBodyRouter(vertx);

        router.get("/quick").respond(r -> {
            var p = r.queryParams();
            String cmd = p.get("cmd");
            if (cmd != null) {
                return commandService.findByCmd(cmd);
            }

            return commandService.search(p.get("q"));
        });

        router.post("/import").respond(r -> {
            vertx.executeBlocking(() -> commandService.importHis(r.body().asPojo(ImportParam.class)));
            return Future.succeededFuture(true);
        });

        router.get("/export").respond(r -> commandService.exportHis());

        router.get("/exportAll").respond(r -> {
            String updateTime = r.queryParams().get("updateTime");
            if (updateTime == null || updateTime.isBlank()) {
                return commandService.find();
            }
            return commandService.findUpdatedSince(LocalDateTime.parse(
                updateTime, DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss")
            ));
        });

        router.post("/enter/:id")
            .respond(r ->  commandService.enter(r.pathParam("id")));

        router.post("/quick")
            .respond(r -> commandService.save(r.body().asPojo(CommandRecord.class).cmd()));

        router.delete("/:id").respond(r -> commandService.delete(r.pathParam("id")));

        router.get("/store/:q").respond(r -> commandService.store(r.pathParam("q")));

        router.get().respond(r -> {
            MultiMap map = r.queryParams();
            var condition = CommandRecord
                .builder()
                .cmd(map.get("cmd"))
                .id(map.get("id"))
                .alias(map.get("alias"))
                .tags(map.getAll("tags"))
                .build();
            return commandService.find(condition);
        });
        router.post().respond(r -> commandService.save(r.body().asPojo(CommandRecord.class)));

        Router root = Router.router(vertx);
        root.route("/cmd/*").subRouter(router);

        return root;
    }
}
