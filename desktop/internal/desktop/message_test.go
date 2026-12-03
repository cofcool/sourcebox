package desktop

import "testing"

func TestIsErrorMessage(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{message: "待办已更新；前往设置同步到服务端。"},
		{message: "保存待办失败：network unavailable", want: true},
		{message: "HTTP 500\ninternal server error", want: true},
		{message: "HTTP 200\nok"},
	}
	for _, tt := range tests {
		if got := isErrorMessage(tt.message); got != tt.want {
			t.Errorf("isErrorMessage(%q) = %t, want %t", tt.message, got, tt.want)
		}
	}
}

func TestShouldShowErrorToastOnlyOnceUntilMessageClears(t *testing.T) {
	w := &Workspace{message: "保存失败：network unavailable"}
	if !w.shouldShowErrorToast() {
		t.Fatal("expected a new error to display a toast")
	}
	if w.shouldShowErrorToast() {
		t.Fatal("the same error should not re-add its toast on every render")
	}

	w.message = "操作成功"
	if w.shouldShowErrorToast() {
		t.Fatal("a success message should not display an error toast")
	}
	w.message = "保存失败：network unavailable"
	if !w.shouldShowErrorToast() {
		t.Fatal("the same error should display again after the message clears")
	}
}
