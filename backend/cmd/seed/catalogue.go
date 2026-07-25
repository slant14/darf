package main

import "github.com/darf/portal/internal/domain"

// seedInstructor is one account to create. Passwords are assigned at run time
// from the shared dev password so the console output stays short.
type seedInstructor struct {
	Key         string // internal handle used to attach videos
	Email       string
	NameRU      string
	NameEN      string
	Sport       domain.Sport
	AccentColor string
	Verified    bool
	Role        domain.Role
	Status      domain.Status
	BioRU       string
	BioEN       string
}

// The four coaches are fixed by the brief (§1), plus an admin and one pending
// sign-up so the approval queue is not empty on a fresh install.
var seedInstructors = []seedInstructor{
	{
		Key: "admin", Email: "admin@darf.app",
		NameRU: "Админ", NameEN: "Admin",
		Sport: domain.SportSoccer, AccentColor: "#22E06B",
		Verified: true, Role: domain.RoleAdmin, Status: domain.StatusActive,
		BioRU: "Администратор платформы DARF.",
		BioEN: "DARF platform administrator.",
	},
	{
		Key: "rich", Email: "rich@darf.app",
		NameRU: "Рич", NameEN: "Rich",
		Sport: domain.SportBoxing, AccentColor: "#8E4A49",
		Verified: true, Role: domain.RoleInstructor, Status: domain.StatusActive,
		BioRU: "Тренер по боксу. Ставлю технику удара и работу на мешке.",
		BioEN: "Boxing coach. Punch mechanics and heavy-bag work.",
	},
	{
		Key: "ricky", Email: "ricky@darf.app",
		NameRU: "Рики", NameEN: "Ricky",
		Sport: domain.SportBoxing, AccentColor: "#B71C1C",
		Verified: true, Role: domain.RoleInstructor, Status: domain.StatusActive,
		BioRU: "Бокс: защита, работа ног и выносливость на дистанции.",
		BioEN: "Boxing: defence, footwork and endurance at range.",
	},
	{
		Key: "pano", Email: "pano@darf.app",
		NameRU: "Пано", NameEN: "Pano",
		Sport: domain.SportSoccer, AccentColor: "#3A6EA5",
		Verified: true, Role: domain.RoleInstructor, Status: domain.StatusActive,
		BioRU: "Футбол: пас, приём и разбор игровых ситуаций.",
		BioEN: "Football: passing, first touch and game situations.",
	},
	{
		Key: "marco", Email: "marco@darf.app",
		NameRU: "Марко", NameEN: "Marco",
		Sport: domain.SportSoccer, AccentColor: "#2E8B7F",
		Verified: true, Role: domain.RoleInstructor, Status: domain.StatusActive,
		BioRU: "Футбол: работа ног, слабая нога и скоростные дриблинги.",
		BioEN: "Football: footwork, weak foot and speed dribbling.",
	},
	{
		Key: "newcoach", Email: "newcoach@darf.app",
		NameRU: "Новый тренер", NameEN: "New Coach",
		Sport: domain.SportBoxing, AccentColor: "#7E57C2",
		Verified: false, Role: domain.RoleInstructor, Status: domain.StatusPending,
		BioRU: "Заявка на подтверждение аккаунта.",
		BioEN: "Awaiting account approval.",
	},
}

// seedVideo is one catalogue entry. `Popularity` scales the generated daily
// views so the top-videos list is stable and believable rather than uniform.
type seedVideo struct {
	Instructor string
	TitleRU    string
	TitleEN    string
	DescRU     string
	DescEN     string
	Sport      domain.Sport
	Level      domain.SkillLevel
	Tags       []string
	Duration   int // seconds
	Points     int // 120–430 per the brief
	IsFree     bool
	Popularity float64 // 0.4 (long tail) … 1.8 (hero lesson)
}

// 21 published lessons, weighted towards the free/novice end of the catalogue
// so the analytics show the "free and novice perform better" shape the brief
// describes.
var seedVideos = []seedVideo{
	// ---- Rich (boxing) ------------------------------------------------------
	{
		Instructor: "rich",
		TitleRU:    "Базовый прямой удар", TitleEN: "The basic straight punch",
		DescRU: "Постановка ног, вращение корпуса и возврат руки в защиту.",
		DescEN: "Foot placement, hip rotation and returning the hand to guard.",
		Sport:  domain.SportBoxing, Level: domain.LevelNovice,
		Tags:     []string{"Руки", "Корпус", "До 10 минут"},
		Duration: 480, Points: 140, IsFree: true, Popularity: 1.8,
	},
	{
		Instructor: "rich",
		TitleRU:    "Разминка перед боксом", TitleEN: "Boxing warm-up",
		DescRU: "Восемь минут суставной разминки перед работой на мешке.",
		DescEN: "Eight minutes of joint mobility before hitting the bag.",
		Sport:  domain.SportBoxing, Level: domain.LevelNovice,
		Tags:     []string{"Разминка", "Кардио", "До 10 минут"},
		Duration: 420, Points: 120, IsFree: true, Popularity: 1.5,
	},
	{
		Instructor: "rich",
		TitleRU:    "Двойка по мешку", TitleEN: "One-two on the heavy bag",
		DescRU: "Связка из двух ударов с переносом веса и контролем дистанции.",
		DescEN: "A two-punch combination with weight transfer and range control.",
		Sport:  domain.SportBoxing, Level: domain.LevelBeginner,
		Tags:     []string{"Боксёрский мешок", "Руки", "Атака"},
		Duration: 660, Points: 190, IsFree: true, Popularity: 1.2,
	},
	{
		Instructor: "rich",
		TitleRU:    "Работа корпусом по мешку", TitleEN: "Body work on the bag",
		DescRU: "Удары по корпусу, смена уровней и выход из размена.",
		DescEN: "Body shots, level changes and exiting the exchange.",
		Sport:  domain.SportBoxing, Level: domain.LevelIntermediate,
		Tags:     []string{"Боксёрский мешок", "Корпус", "Быстрый темп"},
		Duration: 900, Points: 260, IsFree: false, Popularity: 0.9,
	},
	{
		Instructor: "rich",
		TitleRU:    "Серии в быстром темпе", TitleEN: "High-tempo combinations",
		DescRU: "Длинные серии на скорость с контролем дыхания.",
		DescEN: "Long combinations for speed with controlled breathing.",
		Sport:  domain.SportBoxing, Level: domain.LevelAdvanced,
		Tags:     []string{"Атака", "Быстрый темп", "Выносливость"},
		Duration: 1080, Points: 330, IsFree: false, Popularity: 0.6,
	},
	{
		Instructor: "rich",
		TitleRU:    "Спарринг-ритм для опытных", TitleEN: "Sparring rhythm for experts",
		DescRU: "Разбор ритма размена и работы на опережение.",
		DescEN: "Breaking down exchange rhythm and beating the opponent to the punch.",
		Sport:  domain.SportBoxing, Level: domain.LevelExpert,
		Tags:     []string{"Атака", "Защита", "Быстрый темп"},
		Duration: 1320, Points: 430, IsFree: false, Popularity: 0.4,
	},

	// ---- Ricky (boxing) -----------------------------------------------------
	{
		Instructor: "ricky",
		TitleRU:    "Стойка и защита руками", TitleEN: "Stance and hand defence",
		DescRU: "Как держать руки, чтобы не пропускать прямые.",
		DescEN: "Hand position that stops straight punches getting through.",
		Sport:  domain.SportBoxing, Level: domain.LevelNovice,
		Tags:     []string{"Защита", "Руки", "До 10 минут"},
		Duration: 540, Points: 150, IsFree: true, Popularity: 1.6,
	},
	{
		Instructor: "ricky",
		TitleRU:    "Уклоны и нырки", TitleEN: "Slips and rolls",
		DescRU: "Уходим с линии атаки без потери равновесия.",
		DescEN: "Leaving the line of attack without losing balance.",
		Sport:  domain.SportBoxing, Level: domain.LevelBeginner,
		Tags:     []string{"Защита", "Корпус", "Медленный темп"},
		Duration: 720, Points: 200, IsFree: true, Popularity: 1.3,
	},
	{
		Instructor: "ricky",
		TitleRU:    "Работа ног в боксе", TitleEN: "Boxing footwork",
		DescRU: "Шаги, развороты и удержание удобной дистанции.",
		DescEN: "Steps, pivots and holding your preferred range.",
		Sport:  domain.SportBoxing, Level: domain.LevelIntermediate,
		Tags:     []string{"Работа ног", "Защита"},
		Duration: 840, Points: 250, IsFree: false, Popularity: 0.95,
	},
	{
		Instructor: "ricky",
		TitleRU:    "Кардио-раунды", TitleEN: "Cardio rounds",
		DescRU: "Шесть раундов на выносливость без снаряжения.",
		DescEN: "Six endurance rounds, no equipment needed.",
		Sport:  domain.SportBoxing, Level: domain.LevelBeginner,
		Tags:     []string{"Кардио", "Выносливость", "Быстрый темп"},
		Duration: 960, Points: 230, IsFree: true, Popularity: 1.1,
	},
	{
		Instructor: "ricky",
		TitleRU:    "Контратака после защиты", TitleEN: "Counter after the block",
		DescRU: "Мгновенный ответ после уклона или блока.",
		DescEN: "Immediate answer after a slip or a block.",
		Sport:  domain.SportBoxing, Level: domain.LevelAdvanced,
		Tags:     []string{"Защита", "Атака", "Быстрый темп"},
		Duration: 1140, Points: 350, IsFree: false, Popularity: 0.55,
	},

	// ---- Pano (soccer) ------------------------------------------------------
	{
		Instructor: "pano",
		TitleRU:    "Пас внутренней стороной стопы", TitleEN: "Inside-foot passing",
		DescRU: "Точность короткого паса и правильная опорная нога.",
		DescEN: "Short-pass accuracy and correct standing-foot placement.",
		Sport:  domain.SportSoccer, Level: domain.LevelNovice,
		Tags:     []string{"Пас", "До 10 минут"},
		Duration: 450, Points: 130, IsFree: true, Popularity: 1.75,
	},
	{
		Instructor: "pano",
		TitleRU:    "Разминка с мячом", TitleEN: "Warm-up with the ball",
		DescRU: "Разогрев и первые касания перед тренировкой.",
		DescEN: "Getting warm and finding your first touch before training.",
		Sport:  domain.SportSoccer, Level: domain.LevelNovice,
		Tags:     []string{"Разминка", "Работа ног", "До 10 минут"},
		Duration: 400, Points: 120, IsFree: true, Popularity: 1.45,
	},
	{
		Instructor: "pano",
		TitleRU:    "Приём и первый разворот", TitleEN: "First touch and turn",
		DescRU: "Приём мяча с разворотом в свободную зону.",
		DescEN: "Receiving with a turn into open space.",
		Sport:  domain.SportSoccer, Level: domain.LevelBeginner,
		Tags:     []string{"Пас", "Работа ног", "Медленный темп"},
		Duration: 690, Points: 195, IsFree: true, Popularity: 1.15,
	},
	{
		Instructor: "pano",
		TitleRU:    "Длинный пас через линию", TitleEN: "Long ball through the line",
		DescRU: "Техника длинной передачи и выбор момента.",
		DescEN: "Long-pass technique and picking the moment.",
		Sport:  domain.SportSoccer, Level: domain.LevelIntermediate,
		Tags:     []string{"Пас", "Атака"},
		Duration: 810, Points: 265, IsFree: false, Popularity: 0.85,
	},
	{
		Instructor: "pano",
		TitleRU:    "Игра в одно касание", TitleEN: "One-touch play",
		DescRU: "Скорость принятия решений в тесном пространстве.",
		DescEN: "Decision speed in tight spaces.",
		Sport:  domain.SportSoccer, Level: domain.LevelAdvanced,
		Tags:     []string{"Пас", "Быстрый темп", "Атака"},
		Duration: 1020, Points: 340, IsFree: false, Popularity: 0.6,
	},
	{
		Instructor: "pano",
		TitleRU:    "Разбор позиционной атаки", TitleEN: "Positional attack breakdown",
		DescRU: "Как команда вскрывает низкий блок соперника.",
		DescEN: "How a team opens up a deep defensive block.",
		Sport:  domain.SportSoccer, Level: domain.LevelExpert,
		Tags:     []string{"Атака", "Пас", "Медленный темп"},
		Duration: 1260, Points: 420, IsFree: false, Popularity: 0.42,
	},

	// ---- Marco (soccer) -----------------------------------------------------
	{
		Instructor: "marco",
		TitleRU:    "Ведение мяча для начинающих", TitleEN: "Dribbling for beginners",
		DescRU: "Первые шаги в ведении: касания, взгляд, контроль.",
		DescEN: "Dribbling basics: touches, head up, control.",
		Sport:  domain.SportSoccer, Level: domain.LevelNovice,
		Tags:     []string{"Работа ног", "До 10 минут"},
		Duration: 510, Points: 135, IsFree: true, Popularity: 1.65,
	},
	{
		Instructor: "marco",
		TitleRU:    "Слабая нога: база", TitleEN: "Weak foot: the basics",
		DescRU: "Простые упражнения, чтобы догнать слабую ногу.",
		DescEN: "Simple drills to bring your weak foot up to speed.",
		Sport:  domain.SportSoccer, Level: domain.LevelBeginner,
		Tags:     []string{"Слабая нога", "Работа ног", "Медленный темп"},
		Duration: 630, Points: 185, IsFree: true, Popularity: 1.25,
	},
	{
		Instructor: "marco",
		TitleRU:    "Скоростной дриблинг", TitleEN: "Speed dribbling",
		DescRU: "Ведение на скорости с обводкой фишек.",
		DescEN: "Dribbling at pace through cones.",
		Sport:  domain.SportSoccer, Level: domain.LevelIntermediate,
		Tags:     []string{"Работа ног", "Быстрый темп", "Кардио"},
		Duration: 780, Points: 255, IsFree: false, Popularity: 0.9,
	},
	{
		Instructor: "marco",
		TitleRU:    "Выносливость полевого игрока", TitleEN: "Outfield endurance",
		DescRU: "Интервальная работа под игровую нагрузку.",
		DescEN: "Interval work matched to match-day load.",
		Sport:  domain.SportSoccer, Level: domain.LevelAdvanced,
		Tags:     []string{"Выносливость", "Кардио", "Быстрый темп"},
		Duration: 1140, Points: 345, IsFree: false, Popularity: 0.5,
	},
}
