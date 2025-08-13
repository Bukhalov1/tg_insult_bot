#!/usr/bin/python
import time
import random
import csv
import asyncio
from aiogram import Bot, types, Dispatcher
from dotenv import load_dotenv
import os
from datetime import datetime, time as dt_time

# Загрузка токена из .env
load_dotenv()
TOKEN = os.getenv("TOKEN")
if not TOKEN:
    raise ValueError("Токен не найден в файле .env. Убедитесь, что он указан в переменной TOKEN.")
bot = Bot(token=TOKEN)
dp = Dispatcher(bot=bot)
print("Бот инициализирован и готов к работе")

# Путь к CSV файлу
file_path = 'list_of_groups.csv'

# Читаем данные из CSV файла и сохраняем их в множестве для уникальности
group_ids = set()
try:
    with open(file_path, mode='r', encoding='utf-8') as file:
        reader = csv.reader(file)
        for row in reader:
            for item in row:
                if item.strip().isdigit() or (item.strip().startswith('-') and item.strip()[1:].isdigit()):
                    group_ids.add(int(item.strip()))
except FileNotFoundError:
    pass

my_group_id = 397033764
last_insults = []
# Словарь для хранения состояния доброго мода для каждого чата
is_kind = {group_id: 0 for group_id in group_ids}
# Словарь для хранения флага уведомления для каждого чата
kind_mode_notified = {group_id: False for group_id in group_ids}

# Вероятность отправки оскорбления (0.2 = 20%)
INSULT_PROBABILITY = 0.20

# Список добрых сообщений
kind_messages = [
    "Нет, я сегодня добрый",
    "Простите, вынужден отказать, так как включен добрый мод",
    "Мне самому это претит, но не могу из-за доброго мода"
]

# Список пожеланий доброго утра
morning_greetings = [
    "Доброе утро! Пусть ваш день будет полон радости и улыбок!",
    "Всем прекрасного утра! Сегодня будет замечательный день!",
    "Доброе утро, друзья! Пусть удача сопутствует вам сегодня!",
    "С новым днём! Желаю всем счастья и хорошего настроения!",
    "Утро доброе! Пусть оно принесёт вам вдохновение и энергию!",
    "Всем отличного утра! Пусть день будет ярким и продуктивным!",
    "Доброе утро! Желаю вам тепла, уюта и позитива на весь день!",
    "С добрым утром! Пусть сегодня всё у вас получается!",
    "Прекрасного утра! Пусть день будет полон приятных сюрпризов!",
    "Доброе утро, друзья! Желаю вам солнечного настроения!"
]

with open("list_of_insults.csv", mode='r', encoding='utf-8') as file:
    reader = csv.reader(file)
    list_of_insults = next(reader)

def check_group(n):
    if n not in group_ids:
        group_ids.add(n)
        # Инициализируем состояние для нового чата
        is_kind[n] = 0
        kind_mode_notified[n] = False
        with open(file_path, mode='w', newline='', encoding='utf-8') as file:
            writer = csv.writer(file)
            writer.writerow([str(gid) for gid in group_ids])

def rand_func():
    l = len(list_of_insults) - 1
    random.seed(time.time())
    rand1 = random.randint(0, l)
    rand2 = random.randint(0, l)
    combined_rand = (rand1 + rand2) % l
    return combined_rand

def choose_an_insult(last_insults):
    i = 0
    if len(last_insults) >= len(list_of_insults) - 20:
        last_insults.clear()
    while True:
        i += 1
        chosen_insult = list_of_insults[rand_func()]
        if chosen_insult not in last_insults or i > 5:
            break
    last_insults.append(chosen_insult)
    return chosen_insult

async def send_morning_greeting():
    while True:
        now = datetime.now()
        # Проверяем, 8 утра и добрый мод включен для каждого чата
        if now.hour == 8 and now.minute == 57:
            greeting = random.choice(morning_greetings)
            for group_id in group_ids:
                if is_kind.get(group_id, 0) == 1:  # Отправляем только в чаты с добрым модом
                    try:
                        await bot.send_message(group_id, greeting)
                    except Exception as e:
                        print(f"Ошибка отправки в чат {group_id}: {e}")
            # Ждем минуту, чтобы не отправлять повторно в ту же минуту
            await asyncio.sleep(60)
        # Проверяем каждую секунду
        await asyncio.sleep(1)

async def on_startup(_):
    print("TG bot is online")
    # Запускаем задачу отправки утренних сообщений
    asyncio.create_task(send_morning_greeting())

@dp.message()
async def masg_analisys(message: types.Message):
    global is_kind, kind_mode_notified
    print(message.chat.id, message.text)
    message_id = message.message_id
    group_id = message.chat.id
    message_text = message.text.lower()
    check_group(group_id)

    # Команды для переключения режима
    if "добрый мод" in message_text:
        is_kind[group_id] = 1
        kind_mode_notified[group_id] = False
        await bot.send_message(group_id, "Возрадуемся! Добрый мод включен!", reply_to_message_id=message_id)
        return

    if "выключи добрый мод" in message_text or "злой мод" in message_text or "обычный мод" in message_text:
        is_kind[group_id] = 0
        kind_mode_notified[group_id] = False
        await bot.send_message(group_id, "Добрый мод выключен, приготовьтесь к оскорблениям!", reply_to_message_id=message_id)
        return

    # Оскорбительный режим или добрый отклик
    if "оскорби его" in message_text:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            cur_insult = choose_an_insult(last_insults)
            await bot.send_message(group_id, f"Ну ты {cur_insult}", reply_to_message_id=message_id-1)

    if "оскорбить" in message_text and "раз" in message_text:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            name = ''
            tex = ''
            msg = message_text.split()
            for i in msg:
                if i != "оскорбить":
                    name = name + " " + i
                else:
                    break
            times = int(msg[-2])
            if times >= 6:
                times = 5
                tex = "В бесплатном тарифе вы не можете оскорблять более пяти раз.\n\rЧтобы оскоблять неограниченное количество раз, оплатите подписку за 1 TON/мес по адресу UQASJD_wNvEzj5sV_R5a9A8DGpS-mOPTvhFGPDl5cBd3Y6M3\n\r"
                await bot.send_message(group_id, f"{tex}\n\r")
            for i in range(times):
                cur_insult = choose_an_insult(last_insults)
                await bot.send_message(group_id, f"{name} {cur_insult}")
                rand_time = round(random.uniform(0.1, 1.5), 1)
                await asyncio.sleep(rand_time)

    if "оскорби себя" in message_text:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            cur_insult = choose_an_insult(last_insults)
            await bot.send_message(group_id, f"Я бот-оскорбитель этого чата [{group_id}], и я еще тот {cur_insult}")

    if "анекдот дня" in message_text and group_id == my_group_id:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            for i_group in group_ids:
                cur_insult = choose_an_insult(last_insults)
                await bot.send_message(i_group, f"Ты - {cur_insult}, если не посмеёшься над анедотом дня! Кстати вот он.\n\r{message.text}")

    if "добавить оскорбление" in message_text:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            input_str = message_text
            an_insult = input_str.replace("добавить оскорбление ", "")
            list_of_insults.append(an_insult)
            with open("list_of_insults.csv", mode='w', newline='', encoding='utf-8') as file:
                writer = csv.writer(file)
                writer.writerow(list_of_insults)
            await bot.send_message(group_id, f"Спасибо, {an_insult}, я пополнил свой словарный запас", reply_to_message_id=message_id)

    # Проверка на любое оскорбление из list_of_insults
    found_insult = None
    for insult in list_of_insults:
        if insult.lower() in message_text:
            found_insult = insult
            break
    if found_insult:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, f"Ужас! {found_insult}? Не стоит так ругаться...", reply_to_message_id=message_id)
        else:
            cur_insult = choose_an_insult(last_insults)
            await bot.send_message(group_id, f"{found_insult}? А ты тогда {cur_insult}!", reply_to_message_id=message_id)

    if "аргумент" in message_text:
        if is_kind.get(group_id, 0) == 1:
            await bot.send_message(group_id, random.choice(kind_messages), reply_to_message_id=message_id)
        else:
            cur_insult = choose_an_insult(last_insults)
            await bot.send_message(group_id, f"Аргумент не нужен, пидор обнаружен!", reply_to_message_id=message_id)

    if "да" in message_text[-3:]:
        if is_kind.get(group_id, 0) == 1:
            pass
        else:
            if random.random() < INSULT_PROBABILITY:
                yes_list = ["Перда", "Пизда", "Манда", "Елда"]
                r = random.randint(0, len(yes_list)-1)
                await bot.send_message(group_id, f"{yes_list[r]}!", reply_to_message_id=message_id)

    if "нет" in message_text[-4:]:
        if is_kind.get(group_id, 0) == 1:
            pass
        else:
            if random.random() < INSULT_PROBABILITY:
                no_list = ["Пидора ответ", "Сотвори себе минет", "Шлюхи аргумент", "Хер тебе в пакет", "Дрочишь много лет", "Отнеси свой хер в чермет", "Тебя дерёт брюнет", "Получай в дуплет", "Говноед"]
                r = random.randint(0, len(no_list)-1)
                await bot.send_message(group_id, f"{no_list[r]}!", reply_to_message_id=message_id)

    if "анонс:" in message_text:
        message_text = message.text
        group_id = "-1001974589265"  # киты
        await bot.send_message(group_id, f"{message_text[6:]}!")

async def main():
    await dp.start_polling(bot)

if __name__ == "__main__":
    last_insults = []
    asyncio.run(main())
