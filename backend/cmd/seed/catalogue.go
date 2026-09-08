package main

import "github.com/darf/portal/internal/domain"

// seedClub is one customer account with its owner login.
type seedClub struct {
	Key            string // internal handle used to attach the rest of the data
	Name           string
	City           string
	Plan           domain.BillingPlan
	PrimaryColor   string
	SecondaryColor string
	Status         domain.Status
	OwnerName      string
	OwnerEmail     string
	StaffName      string
	StaffEmail     string
	// Students to generate, and how many of them never scanned their code.
	StudentCount int
	NeverScanned int
	// PurchasedCodes is a paid top-up order, so the credit ledger shows both a
	// plan grant and a purchase.
	PurchasedCodes int
	// PendingOrder leaves an unpaid order for the club (and the admin queue).
	PendingOrder int
}

// Three clubs: two live customers on different plans, and one still waiting for
// DARF to approve it so the admin queue is not empty on a fresh install.
var seedClubs = []seedClub{
	{
		Key: "sever", Name: "ФК Северная Звезда", City: "Санкт-Петербург",
		Plan: domain.PlanYearly, PrimaryColor: "#1877E0", SecondaryColor: "#0B1F3A",
		Status:    domain.StatusActive,
		OwnerName: "Игорь Соколов", OwnerEmail: "owner@severnaya.club",
		StaffName: "Мария Крылова", StaffEmail: "staff@severnaya.club",
		StudentCount: 46, NeverScanned: 6, PurchasedCodes: 25, PendingOrder: 40,
	},
	{
		Key: "granit", Name: "ФК Гранит", City: "Екатеринбург",
		Plan: domain.PlanMonthly, PrimaryColor: "#B71C1C", SecondaryColor: "#161616",
		Status:    domain.StatusActive,
		OwnerName: "Алексей Панов", OwnerEmail: "owner@granit.club",
		StudentCount: 24, NeverScanned: 4, PurchasedCodes: 15,
	},
	{
		Key: "vostok", Name: "ФК Восток", City: "Новосибирск",
		Plan: domain.PlanMonthly, PrimaryColor: "#E08A00", SecondaryColor: "#1B3A57",
		Status:    domain.StatusPending,
		OwnerName: "Дмитрий Ершов", OwnerEmail: "owner@vostok.club",
	},
}

// seedTrainer is a coach the club credits its videos to.
type seedTrainer struct {
	Club  string
	Key   string
	Name  string
	Title string
}

var seedTrainers = []seedTrainer{
	{Club: "sever", Key: "pano", Name: "Пано Дмитриев", Title: "Тренер по технике"},
	{Club: "sever", Key: "marco", Name: "Марко Ильин", Title: "Тренер по физподготовке"},
	{Club: "sever", Key: "lena", Name: "Елена Ким", Title: "Тренер вратарей"},
	{Club: "granit", Key: "rus", Name: "Руслан Гаджиев", Title: "Главный тренер"},
	{Club: "granit", Key: "oleg", Name: "Олег Тарасов", Title: "Тренер U15"},
}

// squads are the groups a club splits its roster into.
var squads = []string{"U13", "U15", "U17", "Основной состав"}

// studentNames are Russian first name + surname pairs. Only the name is ever
// stored for a student, which is the whole point of the QR-based identity.
var studentNames = []string{
	"Артём Волков", "Иван Смирнов", "Кирилл Морозов", "Максим Лебедев", "Никита Козлов",
	"Егор Новиков", "Даниил Орлов", "Матвей Соколов", "Тимофей Попов", "Роман Зайцев",
	"Марк Фёдоров", "Лев Кузнецов", "Александр Ершов", "Михаил Гусев", "Дмитрий Беляев",
	"Пётр Крылов", "Илья Сорокин", "Глеб Тихонов", "Савелий Панов", "Арсений Дроздов",
	"Владислав Ковалёв", "Богдан Русаков", "Степан Ефимов", "Фёдор Некрасов", "Ярослав Титов",
	"Григорий Шилов", "Антон Мельников", "Сергей Логинов", "Юрий Ситников", "Виктор Агеев",
	"Олег Родин", "Андрей Демидов", "Николай Жуков", "Вадим Карпов", "Рустам Салимов",
	"Тимур Ахметов", "Амир Валиев", "Давид Саркисян", "Георгий Мхитарян", "Артур Оганесян",
	"Софья Белова", "Анна Гордеева", "Полина Ефремова", "Варвара Исаева", "Дарья Кулагина",
	"Алиса Миронова", "Ева Наумова", "Кира Оськина", "Милана Панкратова", "Ульяна Рогова",
}

// seedVideo is one training. An empty Club marks a general DARF library video
// every club's students receive; otherwise it belongs to that club alone.
type seedVideo struct {
	Club       string
	Trainer    string
	TitleRU    string
	TitleEN    string
	DescRU     string
	DescEN     string
	Level      domain.SkillLevel
	Tags       []string
	Duration   int // seconds
	Points     int
	Popularity float64 // 0.4 (rarely picked) … 1.8 (the drill everyone does)
}

// The DARF library plus each club's own uploads.
var seedVideos = []seedVideo{
	// ---- General DARF library ----------------------------------------------
	{
		TitleRU: "Пас внутренней стороной стопы", TitleEN: "Inside-foot passing",
		DescRU: "Точность короткого паса и правильная опорная нога.",
		DescEN: "Short-pass accuracy and correct standing-foot placement.",
		Level:  domain.LevelNovice, Tags: []string{"Пас", "До 10 минут"},
		Duration: 450, Points: 130, Popularity: 1.8,
	},
	{
		TitleRU: "Разминка с мячом", TitleEN: "Warm-up with the ball",
		DescRU: "Разогрев и первые касания перед тренировкой.",
		DescEN: "Getting warm and finding your first touch before training.",
		Level:  domain.LevelNovice, Tags: []string{"Разминка", "Работа ног", "До 10 минут"},
		Duration: 400, Points: 120, Popularity: 1.7,
	},
	{
		TitleRU: "Приём мяча и первый разворот", TitleEN: "First touch and turn",
		DescRU: "Приём мяча с разворотом в свободную зону.",
		DescEN: "Receiving with a turn into open space.",
		Level:  domain.LevelBeginner, Tags: []string{"Приём мяча", "Работа ног", "Медленный темп"},
		Duration: 690, Points: 195, Popularity: 1.3,
	},
	{
		TitleRU: "Ведение мяча для начинающих", TitleEN: "Dribbling for beginners",
		DescRU: "Первые шаги в ведении: касания, взгляд, контроль.",
		DescEN: "Dribbling basics: touches, head up, control.",
		Level:  domain.LevelNovice, Tags: []string{"Дриблинг", "Работа ног", "До 10 минут"},
		Duration: 510, Points: 135, Popularity: 1.6,
	},
	{
		TitleRU: "Слабая нога: база", TitleEN: "Weak foot: the basics",
		DescRU: "Простые упражнения, чтобы догнать слабую ногу.",
		DescEN: "Simple drills to bring your weak foot up to speed.",
		Level:  domain.LevelBeginner, Tags: []string{"Слабая нога", "Работа ног", "Медленный темп"},
		Duration: 630, Points: 185, Popularity: 1.25,
	},
	{
		TitleRU: "Удар по воротам с хода", TitleEN: "Finishing on the run",
		DescRU: "Постановка стопы и корпуса при ударе в движении.",
		DescEN: "Foot and body position when striking on the move.",
		Level:  domain.LevelIntermediate, Tags: []string{"Удар по воротам", "Атака"},
		Duration: 780, Points: 250, Popularity: 1.1,
	},
	{
		TitleRU: "Скоростной дриблинг", TitleEN: "Speed dribbling",
		DescRU: "Ведение на скорости с обводкой фишек.",
		DescEN: "Dribbling at pace through cones.",
		Level:  domain.LevelIntermediate, Tags: []string{"Дриблинг", "Быстрый темп", "Скорость"},
		Duration: 720, Points: 255, Popularity: 0.95,
	},
	{
		TitleRU: "Оборона один в один", TitleEN: "Defending one-on-one",
		DescRU: "Позиция корпуса и выбор момента для отбора.",
		DescEN: "Body shape and picking the moment to tackle.",
		Level:  domain.LevelIntermediate, Tags: []string{"Защита", "Работа ног"},
		Duration: 840, Points: 260, Popularity: 0.85,
	},
	{
		TitleRU: "Выносливость полевого игрока", TitleEN: "Outfield endurance",
		DescRU: "Интервальная работа под игровую нагрузку.",
		DescEN: "Interval work matched to match-day load.",
		Level:  domain.LevelAdvanced, Tags: []string{"Выносливость", "Кардио", "Быстрый темп"},
		Duration: 1140, Points: 345, Popularity: 0.6,
	},
	{
		TitleRU: "Разбор позиционной атаки", TitleEN: "Positional attack breakdown",
		DescRU: "Как команда вскрывает низкий блок соперника.",
		DescEN: "How a team opens up a deep defensive block.",
		Level:  domain.LevelExpert, Tags: []string{"Атака", "Пас", "Медленный темп"},
		Duration: 1260, Points: 420, Popularity: 0.45,
	},

	// ---- ФК Северная Звезда -------------------------------------------------
	{
		Club: "sever", Trainer: "pano",
		TitleRU: "Наш пас в три касания", TitleEN: "Our three-touch passing drill",
		DescRU: "Клубное упражнение на скорость обработки мяча.",
		DescEN: "The club's drill for speed of ball handling.",
		Level:  domain.LevelBeginner, Tags: []string{"Пас", "Быстрый темп", "Приём мяча"},
		Duration: 600, Points: 200, Popularity: 1.5,
	},
	{
		Club: "sever", Trainer: "pano",
		TitleRU: "Стандарты: угловой", TitleEN: "Set pieces: corner routine",
		DescRU: "Розыгрыш углового, который мы ставим на предсезонке.",
		DescEN: "The corner routine we drill in pre-season.",
		Level:  domain.LevelIntermediate, Tags: []string{"Стандарты", "Атака"},
		Duration: 720, Points: 240, Popularity: 0.9,
	},
	{
		Club: "sever", Trainer: "marco",
		TitleRU: "Скоростная лестница", TitleEN: "Speed ladder circuit",
		DescRU: "Координация и частота шага перед игрой.",
		DescEN: "Coordination and step frequency before a match.",
		Level:  domain.LevelBeginner, Tags: []string{"Скорость", "Работа ног", "Кардио"},
		Duration: 540, Points: 175, Popularity: 1.35,
	},
	{
		Club: "sever", Trainer: "marco",
		TitleRU: "Восстановление после матча", TitleEN: "Post-match recovery",
		DescRU: "Заминка и растяжка на следующий день после игры.",
		DescEN: "Cool-down and stretching the day after a match.",
		Level:  domain.LevelNovice, Tags: []string{"Разминка", "До 10 минут"},
		Duration: 480, Points: 140, Popularity: 1.15,
	},
	{
		Club: "sever", Trainer: "lena",
		TitleRU: "Вратарь: игра ногами", TitleEN: "Goalkeeper: playing out",
		DescRU: "Приём и первый пас вратаря под давлением.",
		DescEN: "A keeper's first touch and pass under pressure.",
		Level:  domain.LevelAdvanced, Tags: []string{"Вратарь", "Пас", "Приём мяча"},
		Duration: 900, Points: 300, Popularity: 0.5,
	},

	// ---- ФК Гранит ----------------------------------------------------------
	{
		Club: "granit", Trainer: "rus",
		TitleRU: "Прессинг в четвёрке", TitleEN: "Pressing in fours",
		DescRU: "Клубная схема прессинга на чужой половине.",
		DescEN: "The club's pressing scheme in the opposition half.",
		Level:  domain.LevelAdvanced, Tags: []string{"Защита", "Выносливость", "Быстрый темп"},
		Duration: 960, Points: 320, Popularity: 0.8,
	},
	{
		Club: "granit", Trainer: "rus",
		TitleRU: "Удар с дальней дистанции", TitleEN: "Long-range shooting",
		DescRU: "Техника удара с 20–25 метров.",
		DescEN: "Striking technique from 20–25 metres.",
		Level:  domain.LevelIntermediate, Tags: []string{"Удар по воротам", "Атака"},
		Duration: 660, Points: 245, Popularity: 1.2,
	},
	{
		Club: "granit", Trainer: "oleg",
		TitleRU: "U15: работа с мячом дома", TitleEN: "U15: ball work at home",
		DescRU: "Домашнее задание для младшей группы, без снаряжения.",
		DescEN: "Homework for the younger group, no equipment needed.",
		Level:  domain.LevelNovice, Tags: []string{"Дриблинг", "Работа ног", "До 10 минут"},
		Duration: 420, Points: 130, Popularity: 1.55,
	},
	{
		Club: "granit", Trainer: "oleg",
		TitleRU: "Слабая нога: наши упражнения", TitleEN: "Weak foot: our drills",
		DescRU: "Тот же принцип, но с клубными связками.",
		DescEN: "The same principle, with the club's own combinations.",
		Level:  domain.LevelBeginner, Tags: []string{"Слабая нога", "Дриблинг"},
		Duration: 690, Points: 205, Popularity: 1.05,
	},
}

// seedRequest is a special-training request in a given state, so the club's
// mailbox and the experts' queue both have something in them.
type seedRequest struct {
	Club        string
	Title       string
	Description string
	Level       domain.SkillLevel
	Tags        []string
	Equipment   string
	Athletes    int
	Status      domain.RequestStatus
	Complexity  domain.Complexity
	PriceCents  int
	ExpertNotes string
}

var seedRequests = []seedRequest{
	{
		Club:  "sever",
		Title: "Ротация тройки в атаке",
		Description: "Хотим упражнение на ротацию тройки нападающих: смена позиций " +
			"на скорости с завершением. На видео показываем схему на макете и на поле.",
		Level: domain.LevelAdvanced, Tags: []string{"Атака", "Пас", "Быстрый темп"},
		Equipment: "12 фишек, 2 мяча", Athletes: 6,
		Status: domain.RequestQuoted, Complexity: domain.ComplexityAdvanced, PriceCents: 48000,
		ExpertNotes: "Упражнение требует распознавания трёх игроков в кадре и оценки " +
			"момента передачи — это продвинутая настройка камеры, но выполнимо.",
	},
	{
		Club:        "sever",
		Title:       "Вратарь: реакция на добивание",
		Description: "Нужно упражнение для вратарей на реакцию после первого сейва.",
		Level:       domain.LevelExpert, Tags: []string{"Вратарь", "Скорость"},
		Equipment: "Ворота, 5 мячей", Athletes: 2,
		Status: domain.RequestSubmitted,
	},
	{
		Club:        "granit",
		Title:       "Отбор мяча в подкате",
		Description: "Разбор техники подката для U17 с контролем безопасности.",
		Level:       domain.LevelIntermediate, Tags: []string{"Защита"},
		Equipment: "Мягкое покрытие", Athletes: 10,
		Status: domain.RequestDraft,
	},
}
