package net.cofcool.sourcebox.internal.api;

import io.vertx.core.Future;
import io.vertx.core.MultiMap;
import io.vertx.core.Vertx;
import io.vertx.ext.web.Router;
import io.vertx.ext.web.RoutingContext;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.List;
import lombok.CustomLog;
import net.cofcool.sourcebox.internal.api.entity.ActionRecord;
import net.cofcool.sourcebox.internal.api.entity.ActionType;
import net.cofcool.sourcebox.internal.api.entity.ActionType.Type;
import net.cofcool.sourcebox.internal.api.entity.CheckList;
import net.cofcool.sourcebox.internal.api.entity.Comment;
import net.cofcool.sourcebox.internal.api.entity.Habit;
import net.cofcool.sourcebox.util.JsonUtil;
import net.cofcool.sourcebox.util.VertxUtils;
import org.apache.commons.lang3.ObjectUtils;

@CustomLog
public class ActionIndex {

    private final ActionService actionService;
    private final Vertx vertx;

    public ActionIndex(Vertx vertx,NoteService noteService) {
        this.actionService = new ActionService(vertx, noteService);
        this.vertx = vertx;
    }

    public Router mountRoute(Router parentRouter) {
        var router = VertxUtils.createBodyRouter(vertx);

        router.get("/example").respond(r -> actionService.example());
        router.get("/types").respond(this::findType);

        router.get("/all").respond(r -> actionService.findAll(ActionRecord.builder()
            .type(r.queryParams().get("type"))
            .build()));
        router.post("/import").respond(r ->
            actionService.importActions(JsonUtil.toPojoList(r.body().buffer().getBytes(), ActionRecord.class))
        );

        router.get("/habit/:id").respond(r -> actionService.findHabitRecord(r.pathParam("id")));
        router.post("/habit").respond(r -> actionService.saveHabit(r.body().asPojo(Habit.HabitRecord.class)));
        router.delete("/habit/:actionId").respond(r -> actionService.deleteHabit(r.pathParam("actionId")));
        router.post("/habit/:actionId").respond(r ->
            actionService.saveHabitValue(r.pathParam("actionId"), r.body().asPojo(CheckList.class))
        );

        router.get("/checklist/:actionId").respond(r -> actionService.findCheckList(r.pathParam("actionId")));
        router.post("/checklist/:actionId")
            .respond(r -> actionService.saveCheckList(r.pathParam("actionId"), r.body().asPojo(CheckList.class), true));
        router.delete("/checklist/:id").respond(r -> actionService.deleteCheckList(r.pathParam("id")));

        router.get("/comment/:actionId").respond(r -> actionService.findComment(r.pathParam("actionId")));
        router.post("/comment/:actionId")
            .respond(r -> actionService.saveComment(r.pathParam("actionId"), r.body().asPojo(Comment.class)));
        router.delete("/comment/:id").respond(r -> actionService.deleteComments(r.pathParam("id")));

        router.get("/recommend").respond(r -> {
            String updateTime = r.queryParams().get("updateTime");
            if (updateTime == null || updateTime.isBlank()) {
                return actionService.findRecommendations();
            }
            return actionService.findRecommendationsUpdatedSince(LocalDateTime.parse(
                updateTime, DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss")
            ));
        });
        router.post("/recommend/:actionId")
            .respond(r -> actionService.recommend(r.pathParam("actionId")));
        router.delete("/recommend/:actionId")
            .respond(r -> actionService.cancelRecommendation(r.pathParam("actionId")));

        router.get("/exportAll").respond(context -> {
            String updateTime = context.queryParams().get("updateTime");
            if (updateTime == null || updateTime.isBlank()) {
                return actionService.find();
            }
            return actionService.findUpdatedSince(LocalDateTime.parse(
                updateTime, DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss")
            ));
        });

        router.get("/statistics/summary").respond(r -> actionService.findStatistics(
            r.queryParams().get("year"),
            r.queryParams().get("state"),
            r.queryParams().get("category")
        ));
        router.get("/statistics/timer").respond(r -> actionService.findTimerDailyStatistics());

        router.get("/book/download/:actionId").handler(r ->
            actionService.findBookDownloadPath(r.pathParam("actionId"))
                .onSuccess(path -> {
                    String fileName = path.getFileName().toString();
                    String encodedFileName = URLEncoder.encode(fileName, StandardCharsets.UTF_8)
                        .replace("+", "%20");
                    r.response()
                        .putHeader("Content-Type", "application/octet-stream")
                        .putHeader(
                            "Content-Disposition",
                            "attachment; filename*=UTF-8''" + encodedFileName
                        )
                        .sendFile(path.toString())
                        .onFailure(error -> {
                            if (!r.response().ended()) {
                                r.response().setStatusCode(404).end("Book file is unavailable");
                            }
                        });
                })
                .onFailure(error -> r.response().setStatusCode(404).end("Book file is unavailable"))
        );

        router.get("/:actionId").respond(r -> actionService.find(r.pathParam("actionId")));

        router.get("/refs/:actionId").respond(r -> actionService.findAllRefs(r.pathParam("actionId")));

        router.get("/statistics/day/:type").respond(r -> actionService.find15DayRecordStatistics(Type.valueOf(r.pathParam("type"))));
        router.get("/statistics/month/:type").respond(r ->
            actionService.findRecordStatistics(Type.valueOf(r.pathParam("type")), "month",
                r.queryParams().get("year"), r.queryParams().get("state"), r.queryParams().get("category")
            )
        );
        router.get("/statistics/year/:type").respond(r ->
            actionService.findRecordStatistics(Type.valueOf(r.pathParam("type")), "year",
                null, r.queryParams().get("state"), r.queryParams().get("category")
            )
        );

        router.post("/actions").respond(r ->
            actionService.saveAll(JsonUtil.toPojoList(r.body().buffer().getBytes(), ActionRecord.class))
        );

        router.post("/syncBooks").respond(r ->
            actionService.saveBooks(JsonUtil.toPojoList(r.body().buffer().getBytes(), ActionRecord.class))
        );

        router.delete("/allActions").respond(r ->
            actionService.deleteByType(Type.valueOf(r.queryParams().get("type")), r.queryParams().get("category"))
        );

        router.get().respond(r -> finaAction(r, null));
        router.get("/todo").respond(r -> finaAction(r, Type.todo));

        router.post().respond(r -> actionService.saveAction(r.body().asPojo(ActionRecord.class)));

        router.delete("/:actionId").respond(r -> actionService.deleteActions(r.pathParam("actionId")));

        parentRouter.route("/action/*").subRouter(router);

        return router;
    }

    private Future<List<ActionRecord>> finaAction(RoutingContext r, Type type) {
        MultiMap map = r.queryParams();
        String id = map.get("id");
        var condition = ActionRecord
            .builder()
            .type(type == null ? map.get("type") : type.name())
            .name(map.get("name"))
            .state(map.get("state"))
            .category(map.get("category"))
            .labels(map.get("labels"))
            .id(id == null ? ActionRecord.GENERATED : id)
            .build();
        try {
            int page = parsePageParameter(map.get("page"), ActionService.DEFAULT_PAGE);
            int size = parsePageParameter(map.get("size"), ActionService.DEFAULT_PAGE_SIZE);
            return actionService.find(condition, page, size, map.get("year"));
        } catch (NumberFormatException e) {
            return Future.failedFuture(e);
        }
    }

    private int parsePageParameter(String value, int defaultValue) {
        return value == null ? defaultValue : Integer.parseInt(value);
    }

    private Future<?> findType(RoutingContext r) {
        var type = r.queryParam("type");
        if (ObjectUtils.isEmpty(type)) {
            return actionService.findAllType();
        } else {
            return actionService.findType(ActionType.builder().type(type.get(0)).build());
        }
    }
}
