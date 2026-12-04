package net.cofcool.sourcebox.internal.api;

import io.vertx.core.Future;
import io.vertx.core.json.JsonObject;
import net.cofcool.sourcebox.internal.api.entity.KosyncProgress;
import net.cofcool.sourcebox.internal.api.entity.KosyncUser;
import net.cofcool.sourcebox.util.RepositoryUtil;
import net.cofcool.sourcebox.util.SqlRepository;
import net.cofcool.sourcebox.util.Utils;

import java.security.SecureRandom;
import java.time.LocalDateTime;
import java.util.HexFormat;
import java.util.Objects;

public class KosyncService {

    private static final SecureRandom RANDOM = new SecureRandom();

    private final SqlRepository<KosyncUser> userRepository =
        RepositoryUtil.getRepository(KosyncUser.class);
    private final SqlRepository<KosyncProgress> progressRepository =
        RepositoryUtil.getRepository(KosyncProgress.class);

    public Future<KosyncUser> createUser(String username, String password) {
        if (!isValidUsername(username) || password == null || password.isBlank()) {
            return Future.failedFuture(new KosyncException(400, "Invalid username or password"));
        }

        return userRepository.find(username).recover(error -> {
            if (error.getMessage() != null
                && (error.getMessage().contains("No data")
                    || error.getMessage().contains("Can not find"))) {
                return Future.succeededFuture(null);
            }
            return Future.failedFuture(error);
        }).compose(existing -> {
            if (existing != null) {
                return Future.failedFuture(new KosyncException(409, "Username already exists"));
            }
            try {
                String salt = HexFormat.of().formatHex(RANDOM.generateSeed(16));
                return userRepository.save(KosyncUser.builder()
                    .username(username)
                    .passwordSalt(salt)
                    .passwordHash(Utils.md5(password))
                    .createTime(LocalDateTime.now())
                    .build());
            } catch (Exception e) {
                return Future.failedFuture(e);
            }
        });
    }

    public Future<Boolean> authenticate(String username, String password) {
        if (!isValidUsername(username) || password == null) {
            return Future.succeededFuture(false);
        }
        return userRepository.find(username)
            .map(user -> verifyPassword(password, user.passwordSalt(), user.passwordHash()))
            .recover(error -> Future.succeededFuture(false));
    }

    public Future<KosyncProgress> saveProgress(String username, JsonObject body) {
        String document = body.getString("document");
        String progress = body.getString("progress", "");
        if (document == null || document.isBlank()) {
            return Future.failedFuture(new KosyncException(400, "Document is required"));
        }

        Number timestampValue = body.getNumber("timestamp");
        long timestamp = timestampValue == null
            ? System.currentTimeMillis() / 1000
            : timestampValue.longValue();
        if (timestamp <= 0) {
            timestamp = System.currentTimeMillis() / 1000;
        }

        Double percentage = body.getDouble("percentage");
        if (percentage == null) {
            Number value = body.getNumber("percentage");
            percentage = value == null ? 0.0 : value.doubleValue();
        }

        String id = username + ":" + document;
        String nowDevice = body.getString("device", "");
        String nowDeviceId = body.getString("device_id", "");
        long resolvedTimestamp = timestamp;
        double resolvedPercentage = percentage;
        KosyncProgress incoming = KosyncProgress.builder()
            .id(id)
            .username(username)
            .document(document)
            .progress(progress)
            .percentage(resolvedPercentage)
            .device(nowDevice)
            .deviceId(nowDeviceId)
            .progressTimestamp(resolvedTimestamp)
            .updateTime(LocalDateTime.now())
            .build();

        return progressRepository.find(id).recover(error -> Future.succeededFuture(null))
            .compose(existing -> {
                if (existing == null || resolvedTimestamp >= existing.progressTimestamp()) {
                    return progressRepository.save(incoming);
                }
                return Future.succeededFuture(existing);
            });
    }

    public Future<KosyncProgress> findProgress(String username, String document) {
        return progressRepository.find(username + ":" + document)
            .recover(error -> Future.failedFuture(new KosyncException(404, "Progress not found")));
    }

    private static boolean isValidUsername(String username) {
        return username != null
            && !username.isEmpty()
            && username.length() <= 100
            && username.matches("[A-Za-z0-9._@-]+");
    }

    private static boolean verifyPassword(String password, String salt, String expectedHash) {
        return Objects.equals(expectedHash, password);
    }

    public static class KosyncException extends Exception {
        private final int status;

        public KosyncException(int status, String message) {
            super(message);
            this.status = status;
        }

        public int status() {
            return status;
        }
    }
}
