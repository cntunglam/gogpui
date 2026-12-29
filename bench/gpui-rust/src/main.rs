// The screen of cmd/demo/cards, drawn with Rust GPUI for comparison.
use gpui::*;
use std::borrow::Cow;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

const FONT: &[u8] = include_bytes!("../assets/Inter-Regular.ttf");
const COUNT: usize = 600;

struct Cards {
    frame: usize,
    drawn: usize,
    since: Instant,
}

impl Cards {
    fn report(&mut self) {
        self.drawn += 1;
        if self.since.elapsed() >= Duration::from_secs(1) {
            let t = SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_secs_f64();
            println!("t={t:.3} frames={}", self.drawn);
            self.drawn = 0;
            self.since = Instant::now();
        }
    }
}

impl Render for Cards {
    fn render(&mut self, window: &mut Window, _cx: &mut Context<Self>) -> impl IntoElement {
        self.report();
        self.frame += 1;
        window.request_animation_frame();
        let frame = self.frame;
        let line = |text: String, color: u32| {
            div().text_size(px(8.)).line_height(px(9.6)).text_color(rgb(color)).child(text)
        };
        div()
            .size_full()
            .bg(rgb(0x080808))
            .font_family("Inter")
            .flex()
            .flex_wrap()
            .content_start()
            .children((0..COUNT).map(|i| {
                let value = (frame + i * 37) % 1000;
                div().id(i).w(px(42.)).h(px(39.)).p(px(1.)).child(
                    div()
                        .size_full()
                        .rounded(px(4.))
                        .bg(rgb(0x161616))
                        .border_1()
                        .border_color(rgb(0x2d2d2d))
                        .overflow_hidden()
                        .hover(|s| s.bg(rgb(0x333333)))
                        .p(px(1.))
                        .flex()
                        .flex_col()
                        .child(line(format!("Item {i}"), 0xaeaeae))
                        .child(line(format!("{value}"), 0xfafafa))
                        .child(
                            div()
                                .h(px(2.))
                                .w(px(36. * value as f32 / 1000.))
                                .rounded(px(1.))
                                .bg(rgb(0x3b5cf6)),
                        ),
                )
            }))
    }
}

// Shows the window without giving it keyboard focus.
fn order_front() {
    use objc2::{class, msg_send, runtime::AnyObject};
    unsafe {
        let app: *mut AnyObject = msg_send![class!(NSApplication), sharedApplication];
        let windows: *mut AnyObject = msg_send![app, windows];
        let count: usize = msg_send![windows, count];
        for i in 0..count {
            let window: *mut AnyObject = msg_send![windows, objectAtIndex: i];
            let _: () = msg_send![window, orderFrontRegardless];
        }
    }
}

fn main() {
    gpui_platform::application().run(|cx| {
        cx.text_system().add_fonts(vec![Cow::Borrowed(FONT)]).unwrap();
        let bounds = Bounds::centered(None, size(px(1280.), px(800.)), cx);
        let options = WindowOptions {
            window_bounds: Some(WindowBounds::Windowed(bounds)),
            focus: false,
            inactive_frame_interval: None,
            thermal_frame_interval: None,
            low_power_frame_interval: None,
            ..Default::default()
        };
        cx.open_window(options, |_, cx| {
            cx.new(|_| Cards { frame: 0, drawn: 0, since: Instant::now() })
        })
        .detach();
        cx.spawn(async move |cx| {
            cx.background_executor().timer(Duration::from_millis(500)).await;
            order_front();
        })
        .detach();
    });
}
