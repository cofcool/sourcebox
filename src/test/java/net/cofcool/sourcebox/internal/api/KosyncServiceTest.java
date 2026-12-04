package net.cofcool.sourcebox.internal.api;

import io.vertx.core.Vertx;
import io.vertx.core.json.JsonObject;
import io.vertx.junit5.VertxExtension;
import io.vertx.junit5.VertxTestContext;
import net.cofcool.sourcebox.BaseTest;
import net.cofcool.sourcebox.util.SqlRepository;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

@ExtendWith(VertxExtension.class)
class KosyncServiceTest extends BaseTest {

    private static KosyncService service;

    @BeforeAll
    static void setup(Vertx vertx) {
        SqlRepository.init(vertx);
        service = new KosyncService();
    }

    @Test
    void createsAndAuthenticatesUser(VertxTestContext context) {
        service.createUser("kosync_test", "secret")
            .compose(user -> service.authenticate("kosync_test", "5ebe2294ecd0e0f08eab7690d2a6ee69"))
            .onComplete(context.succeeding(authorized -> context.verify(() -> {
                assertTrue(authorized);
                context.completeNow();
            })));
    }

    @Test
    void rejectsWrongPassword(VertxTestContext context) {
        service.authenticate("kosync_test", "wrong")
            .onComplete(context.succeeding(authorized -> context.verify(() -> {
                assertFalse(authorized);
                context.completeNow();
            })));
    }

    @Test
    void savesNewestProgressOnly(VertxTestContext context) {
        JsonObject newer = new JsonObject()
            .put("document", "book-hash")
            .put("progress", "chapter-3")
            .put("percentage", 0.7)
            .put("device", "test")
            .put("device_id", "test-1")
            .put("timestamp", 200);
        JsonObject older = new JsonObject()
            .put("document", "book-hash")
            .put("progress", "chapter-1")
            .put("percentage", 0.2)
            .put("device", "test")
            .put("device_id", "test-1")
            .put("timestamp", 100);

        service.saveProgress("kosync_test", newer)
            .compose(saved -> service.saveProgress("kosync_test", older))
            .compose(saved -> service.findProgress("kosync_test", "book-hash"))
            .onComplete(context.succeeding(progress -> context.verify(() -> {
                assertEquals("chapter-3", progress.progress());
                assertEquals(0.7, progress.percentage());
                context.completeNow();
            })));
    }
}
