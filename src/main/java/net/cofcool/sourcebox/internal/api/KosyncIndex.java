package net.cofcool.sourcebox.internal.api;

import io.vertx.core.Vertx;
import io.vertx.core.json.JsonObject;
import io.vertx.ext.web.Router;
import io.vertx.ext.web.RoutingContext;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import net.cofcool.sourcebox.util.VertxUtils;

public class KosyncIndex {

    public static Router buildRouter(Vertx vertx) {
        var router = VertxUtils.createBodyRouter(vertx);
        var service = new KosyncService();

        router.post("/users/create").handler(context -> createUser(context, service));
        router.get("/users/auth").handler(context -> authenticate(context, service));
        router.put("/syncs/progress").handler(context -> saveProgress(context, service));
        router.get("/syncs/progress/:document").handler(context -> findProgress(context, service));

        var rootRouter = Router.router(vertx);
        rootRouter.route("/kosync/*").subRouter(router);
        return rootRouter;
    }

    private static void createUser(RoutingContext context, KosyncService service) {
        JsonObject body = context.body().asJsonObject();
        String username = body.getString("username");
        String password = body.getString("password");

        service.createUser(username, password).onComplete(result -> {
            if (result.succeeded()) {
                context.response()
                    .setStatusCode(201)
                    .putHeader("Content-Type", "application/json")
                    .end(new JsonObject()
                        .put("username", result.result().username())
                        .encode());
            } else {
                respondError(context, result.cause());
            }
        });
    }

    private static void authenticate(RoutingContext context, KosyncService service) {
        Credentials credentials = readCredentials(context);
        if (credentials == null && context.body().asJsonObject() != null) {
            JsonObject body = context.body().asJsonObject();
            if (body.containsKey("username") && body.containsKey("password")) {
                credentials = new Credentials(body.getString("username"), body.getString("password"));
            }
        }
        if (credentials == null) {
            context.response().setStatusCode(401).putHeader("Content-Type", "application/json")
                .end(new JsonObject().put("authorized", false).encode());
            return;
        }

        Credentials resolvedCredentials = credentials;
        service.authenticate(resolvedCredentials.username(), resolvedCredentials.password()).onSuccess(authorized ->
            context.response()
                .setStatusCode(authorized ? 200 : 401)
                .putHeader("Content-Type", "application/json")
                .end(new JsonObject()
                    .put("authorized", authorized)
                    .put("username", resolvedCredentials.username())
                    .encode()));
    }

    private static void saveProgress(RoutingContext context, KosyncService service) {
        Credentials credentials = readCredentials(context);
        if (credentials == null) {
            unauthorized(context);
            return;
        }

        service.authenticate(credentials.username(), credentials.password()).onSuccess(authorized -> {
            if (!authorized) {
                unauthorized(context);
                return;
            }
            JsonObject body = context.body().asJsonObject();
            service.saveProgress(credentials.username(), body).onComplete(result -> {
                if (result.succeeded()) {
                    context.response().setStatusCode(200).putHeader("Content-Type", "application/json")
                        .end(progressJson(result.result()).encode());
                } else {
                    respondError(context, result.cause());
                }
            });
        });
    }

    private static void findProgress(RoutingContext context, KosyncService service) {
        Credentials credentials = readCredentials(context);
        if (credentials == null) {
            unauthorized(context);
            return;
        }

        service.authenticate(credentials.username(), credentials.password()).onSuccess(authorized -> {
            if (!authorized) {
                unauthorized(context);
                return;
            }
            service.findProgress(credentials.username(), context.pathParam("document"))
                .onComplete(result -> {
                    if (result.succeeded()) {
                        context.response().setStatusCode(200).putHeader("Content-Type", "application/json")
                            .end(progressJson(result.result()).encode());
                    } else {
                        respondError(context, result.cause());
                    }
                });
        });
    }

    private static JsonObject progressJson(net.cofcool.sourcebox.internal.api.entity.KosyncProgress progress) {
        return new JsonObject()
            .put("document", progress.document())
            .put("progress", progress.progress())
            .put("percentage", progress.percentage())
            .put("device", progress.device())
            .put("device_id", progress.deviceId())
            .put("timestamp", progress.progressTimestamp());
    }

    private static Credentials readCredentials(RoutingContext context) {
        String authorization = context.request().getHeader("Authorization");
        if (authorization != null && authorization.regionMatches(true, 0, "Basic ", 0, 6)) {
            try {
                String encoded = authorization.substring(6).trim();
                String decoded = new String(Base64.getDecoder().decode(encoded), StandardCharsets.UTF_8);
                int separator = decoded.indexOf(':');
                if (separator > 0) {
                    return new Credentials(decoded.substring(0, separator), decoded.substring(separator + 1));
                }
            } catch (IllegalArgumentException ignored) {
                return null;
            }
        }

        String username = context.request().getHeader("X-Auth-User");
        String password = context.request().getHeader("X-Auth-Key");
        if (username != null && password != null) {
            return new Credentials(username, password);
        }
        return null;
    }

    private static void unauthorized(RoutingContext context) {
        context.response().setStatusCode(401).putHeader("Content-Type", "application/json")
            .end(new JsonObject().put("authorized", false).encode());
    }

    private static void respondError(RoutingContext context, Throwable error) {
        int status = error instanceof KosyncService.KosyncException kosyncException
            ? kosyncException.status()
            : 500;
        context.response().setStatusCode(status).putHeader("Content-Type", "application/json")
            .end(new JsonObject().put("error", error.getMessage()).encode());
    }

    private record Credentials(String username, String password) {
    }
}
