package net.cofcool.sourcebox.runner;

import io.vertx.core.*;
import io.vertx.core.json.JsonObject;
import io.vertx.ext.auth.authentication.CredentialValidationException;
import io.vertx.ext.auth.authentication.Credentials;
import io.vertx.ext.auth.authentication.UsernamePasswordCredentials;
import io.vertx.ext.web.Router;
import io.vertx.ext.web.handler.FileSystemAccess;
import io.vertx.ext.web.handler.LoggerHandler;
import io.vertx.ext.web.handler.StaticHandler;
import lombok.CustomLog;
import net.cofcool.sourcebox.*;
import net.cofcool.sourcebox.Tool.Args;
import net.cofcool.sourcebox.Tool.RunnerType;
import net.cofcool.sourcebox.internal.api.CommandIndex;
import net.cofcool.sourcebox.internal.api.KosyncIndex;
import net.cofcool.sourcebox.internal.api.LuceneSearchService;
import net.cofcool.sourcebox.internal.api.NoteIndex;
import net.cofcool.sourcebox.internal.api.PhotoIndex;
import net.cofcool.sourcebox.util.DataSize;
import net.cofcool.sourcebox.util.SqlRepository;
import net.cofcool.sourcebox.util.VertxDeployer;
import net.cofcool.sourcebox.util.VertxUtils;

import java.io.File;
import java.lang.management.ManagementFactory;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

import static net.cofcool.sourcebox.ToolRunner.PASSWD_KEY;
import static net.cofcool.sourcebox.ToolRunner.USER_KEY;

@CustomLog
public class WebVerticle extends AbstractVerticle implements VertxDeployer {

    private static final List<ToolName> WEB_TOOLS = List.of(
        ToolName.todo, ToolName.hisRecord,
        ToolName.bookRecord, ToolName.timer,
        ToolName.habits, ToolName.photo
    );

    private Credentials usernamePasswordCredentials;
    private final RunnerType runnerType = RunnerType.WEB;
    private final Function<Tool, ToolContext> contextSupplier = a -> new WebRunner.WebToolContext();

    @Override
    public void init(Vertx vertx, Context context) {
        super.init(vertx, context);
        SqlRepository.init(vertx);
    }

    @Override
    public void stop(Promise<Void> stopPromise) {
        LuceneSearchService.close(vertx).onComplete(result -> {
            SqlRepository.closePool();
            if (result.succeeded()) {
                stopPromise.complete();
            } else {
                stopPromise.fail(result.cause());
            }
        });
    }

    @Override
    public void start(Promise<Void> startPromise) throws Exception {
        VertxUtils
            .initHttpServer(
                vertx,
                startPromise,
                build(usernamePasswordCredentials),
                Integer.parseInt((String) App.getGlobalConfig(ToolRunner.PORT_KEY)),
                log
            );
    }

    @Override
    public Future<String> deploy(Vertx vertx, Verticle verticle, Args args) {
        args.getArgVal(USER_KEY).ifPresent(a -> {
            usernamePasswordCredentials = new UsernamePasswordCredentials(
                a,
                args.readArg(PASSWD_KEY)
                    .requiredVal("If username is not null, password must also not be null")
            ) {
                @Override
                public <V> void checkValid(V arg) throws CredentialValidationException {
                    super.checkValid(arg);
                    if (arg instanceof JsonObject credentials) {
                        if (!(getUsername().equals(credentials.getString("username"))
                            && getPassword().equals(credentials.getString("password")))) {
                            throw new CredentialValidationException(
                                "Username or password error");
                        }
                    }
                }
            };
            log.info("Enable basicAuth");
        });
        return VertxDeployer.super.deploy(vertx, verticle, args);
    }

    private Router build(Credentials credentials) {
        var router = Router.router(vertx);
        var tools = App.supportTools(runnerType);
        var webTools = new ArrayList<>(WEB_TOOLS);
        webTools.addAll(tools.stream().map(Tool::name).toList());

        router.route().handler(VertxUtils.bodyHandler(null));
        router.route().handler(LoggerHandler.create());

        if (credentials != null) {
            VertxUtils.basicAuth(router, vertx, credentials);
        }

        router.errorHandler(500, r -> {
            log.error("Request error", r.failure());
            r.json(new JsonObject().put("error", r.failure().getMessage()));
        });

        router.get("/health")
            .respond(r -> Future.succeededFuture(jvmHealth()));

        router.get("/")
            .respond(r -> Future.succeededFuture(webTools));

        router.get("/help")
            .respond(r ->
                Future.succeededFuture(
                    tools.stream()
                        .map(t ->
                            new JsonObject().put(
                                t.name().name(),
                                JsonObject.of("desc", t.name().toString(), "help",
                                    t.config().toHelpString())
                            )
                        )
                        .reduce(new JsonObject(), JsonObject::mergeIn)
                )
            );

        router.get("/help.html").handler(r ->
            r.response()
                .putHeader("Content-Type", "text/html; charset=utf-8")
                .end(helpHtml(tools))
        );

        router.get("/resource/:name")
            .handler(r -> {
                var name = r.pathParam("name");
                r.attachment(name).response().sendFile(VertxUtils.resourcePath(name));
            });

        router.route("/web/*").handler(VertxUtils.webrootHandler());

        VertxUtils.uploadRoute(
            router,
            (f, r) -> f.uploadedFileName(),
            null
        );

        var globalConfig = VertxDeployer.getSharedArgs(vertx);

        router.get("/config")
            .handler(c -> {
                c.json(globalConfig);
            });
        globalConfig.getArgVal(ToolRunner.WEB_FILE_SHARE_KEY).filter(v -> !v.isBlank()).ifPresent(v -> {
            router.get("/fileshare/*").handler(
                StaticHandler
                    .create(FileSystemAccess.ROOT, v)
                    .setDirectoryTemplate(VertxUtils.webrootPath() + File.separator + "vertx-web-directory.html")
                    .setDirectoryListing(true)
            );
        });

        router.route("/*").subRouter(NoteIndex.buildRouter(vertx));
        router.route("/*").subRouter(CommandIndex.buildRouter(vertx));
        router.route("/*").subRouter(PhotoIndex.buildRouter(vertx));
        router.route("/*").subRouter(KosyncIndex.buildRouter(vertx));

        for (Tool tool : tools) {
            String toolName = tool.name().name();
            var path = "/" + toolName;
            if (!(tool instanceof WebTool)) {
                router.post(path).respond(r -> {
                    var args = new Args();
                    r.body().asJsonObject()
                        .forEach(e -> args.arg(e.getKey(), (String) e.getValue()));
                    var webToolContext = contextSupplier.apply(tool);
                    args.copyConfigFrom(globalConfig.removePrefix(toolName))
                        .copyConfigFrom(tool.config())
                        .context(webToolContext);

                    try {
                        tool.run(args);
                        return Future.succeededFuture(webToolContext.toObject());
                    } catch (Exception e) {
                        return Future.succeededFuture(Map.of("result", e.getMessage()));
                    }
                });
            }
        }
        return router;
    }

    private static JsonObject jvmHealth() {
        var runtime = ManagementFactory.getRuntimeMXBean();
        var memory = ManagementFactory.getMemoryMXBean();
        var threads = ManagementFactory.getThreadMXBean();
        var garbageCollectors = ManagementFactory.getGarbageCollectorMXBeans()
            .stream()
            .map(gc -> JsonObject.of(
                "name", gc.getName(),
                "collectionCount", gc.getCollectionCount(),
                "collectionTimeMillis", gc.getCollectionTime()
            ))
            .toList();

        return JsonObject.of(
            "status", "UP",
            "disks", java.util.Arrays.stream(File.listRoots())
                .map(root -> JsonObject.of(
                    "path", root.getPath(),
                    "total", new DataSize(root.getTotalSpace()),
                    "free", new DataSize(root.getFreeSpace()),
                    "usable", new DataSize(root.getUsableSpace())
                ))
                .toList(),
            "jvm", JsonObject.of(
                "version", runtime.getVmVersion(),
                "uptimeMillis", runtime.getUptime(),
                "availableProcessors", Runtime.getRuntime().availableProcessors(),
                "memory", JsonObject.of(
                    "heap", memoryUsage(memory.getHeapMemoryUsage()),
                    "nonHeap", memoryUsage(memory.getNonHeapMemoryUsage())
                ),
                "threads", JsonObject.of(
                    "live", threads.getThreadCount(),
                    "daemon", threads.getDaemonThreadCount(),
                    "peak", threads.getPeakThreadCount()
                ),
                "garbageCollectors", garbageCollectors
            )
        );
    }

    private static JsonObject memoryUsage(java.lang.management.MemoryUsage usage) {
        return JsonObject.of(
            "used", new DataSize(usage.getUsed()),
            "committed", new DataSize(usage.getCommitted()),
            "max", new DataSize(usage.getMax())
        );
    }

    private static String helpHtml(Collection<Tool> tools) {
        var html = new StringBuilder("<!doctype html><html lang=\"zh-CN\"><head>")
            .append("<meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
            .append("<title>帮助文档</title><style>")
            .append("body{font:15px/1.5 sans-serif;margin:2rem auto;padding:0 1rem;max-width:1000px;color:#222}")
            .append("h1{font-size:1.8rem}h2{font-size:1.25rem;margin:1.5rem 0 .5rem}")
            .append("table{border-collapse:collapse;width:100%;margin-bottom:1.5rem}th,td{border:1px solid #ccc;padding:.5rem;text-align:left;vertical-align:top}")
            .append("th{background:#f2f2f2}code{overflow-wrap:anywhere}@media(max-width:600px){body{margin:1rem auto}table{font-size:.9rem}}")
            .append("</style></head><body><h1>参数帮助</h1>");
        for (Tool tool : tools) {
            html.append("<section><h2>").append(escapeHtml(tool.name().name())).append("</h2>")
                .append("<table><thead><tr><th>参数</th><th>说明</th><th>要求</th><th>默认值</th><th>示例</th></tr></thead><tbody>");
            tool.config().values().forEach(arg -> html.append("<tr><td><code>--")
                .append(escapeHtml(arg.key())).append("</code></td><td>")
                .append(escapeHtml(arg.desc())).append("</td><td>")
                .append(arg.required() ? "必填" : "可选").append("</td><td>")
                .append(escapeHtml(arg.val())).append("</td><td>")
                .append(escapeHtml(arg.demo())).append("</td></tr>"));
            html.append("</tbody></table></section>");
        }
        return html.append("</body></html>").toString();
    }

    private static String escapeHtml(String value) {
        if (value == null || value.isEmpty()) {
            return "-";
        }
        return value.replace("&", "&amp;")
            .replace("<", "&lt;")
            .replace(">", "&gt;")
            .replace("\"", "&quot;")
            .replace("'", "&#39;");
    }
}
