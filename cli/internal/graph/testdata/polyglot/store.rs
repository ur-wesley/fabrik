pub struct Counter {
    pub n: i32,
}

pub trait Greet {
    fn greet(&self) -> String;
}

impl Greet for Counter {
    fn greet(&self) -> String {
        self.n.to_string()
    }
}

impl Counter {
    pub fn new() -> Self {
        Counter { n: 0 }
    }
}

pub fn SameName() {}
