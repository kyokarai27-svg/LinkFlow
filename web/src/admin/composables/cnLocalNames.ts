// 中文本地化补丁:country-state-city 库的城市/州数据全是拼音/英文,
// 这里手动维护一份"英文 → 中文"的映射,用于 zh 语言下展示。
//
// 重要:value 始终是英文(必须和 GeoIP 服务返回的字符串一致),
// 这份映射只影响下拉选项和列表展示的 LABEL。

export const CN_PROVINCES: Record<string, string> = {
  Anhui: '安徽',
  Beijing: '北京',
  Chongqing: '重庆',
  Fujian: '福建',
  Gansu: '甘肃',
  Guangdong: '广东',
  Guangxi: '广西',
  Guizhou: '贵州',
  Hainan: '海南',
  Hebei: '河北',
  Heilongjiang: '黑龙江',
  Henan: '河南',
  'Hong Kong': '香港',
  Hubei: '湖北',
  Hunan: '湖南',
  'Inner Mongolia': '内蒙古',
  Jiangsu: '江苏',
  Jiangxi: '江西',
  Jilin: '吉林',
  Liaoning: '辽宁',
  Macau: '澳门',
  Macao: '澳门',
  Ningxia: '宁夏',
  Qinghai: '青海',
  Shaanxi: '陕西',
  Shandong: '山东',
  Shanghai: '上海',
  Shanxi: '山西',
  Sichuan: '四川',
  Taiwan: '台湾',
  Tianjin: '天津',
  Tibet: '西藏',
  Xinjiang: '新疆',
  Yunnan: '云南',
  Zhejiang: '浙江',
}

export const CN_CITIES: Record<string, string> = {
  // === 直辖市 / 港澳台 ===
  Beijing: '北京',
  Shanghai: '上海',
  Tianjin: '天津',
  Chongqing: '重庆',
  'Hong Kong': '香港',
  Macau: '澳门',
  Macao: '澳门',
  Taipei: '台北',
  Kaohsiung: '高雄',
  Taichung: '台中',
  Tainan: '台南',
  'New Taipei': '新北',

  // === 长三角 - 浙江 ===
  Hangzhou: '杭州',
  Ningbo: '宁波',
  Wenzhou: '温州',
  Shaoxing: '绍兴',
  Jiaxing: '嘉兴',
  Huzhou: '湖州',
  Jinhua: '金华',
  Quzhou: '衢州',
  Lishui: '丽水',
  Taizhou: '台州',
  Zhoushan: '舟山',
  Yiwu: '义乌',
  Xiaoshan: '萧山',
  Yuyao: '余姚',
  Zhuji: '诸暨',
  Xianju: '仙居',
  Cixi: '慈溪',
  Wenling: '温岭',
  Yongkang: '永康',
  Linhai: '临海',

  // === 长三角 - 江苏 ===
  Nanjing: '南京',
  Suzhou: '苏州',
  Wuxi: '无锡',
  Changzhou: '常州',
  Nantong: '南通',
  Yangzhou: '扬州',
  Xuzhou: '徐州',
  Yancheng: '盐城',
  Zhenjiang: '镇江',
  Lianyungang: '连云港',
  Suqian: '宿迁',
  "Huai'an": '淮安',
  Huaian: '淮安',
  Kunshan: '昆山',
  Jiangyin: '江阴',
  Zhangjiagang: '张家港',

  // === 长三角 - 安徽 ===
  Hefei: '合肥',
  Wuhu: '芜湖',
  'Ma\'anshan': '马鞍山',
  Maanshan: '马鞍山',
  Bengbu: '蚌埠',
  Anqing: '安庆',
  Huangshan: '黄山',
  Fuyang: '阜阳',

  // === 珠三角 - 广东 ===
  Guangzhou: '广州',
  Shenzhen: '深圳',
  Foshan: '佛山',
  Dongguan: '东莞',
  Zhuhai: '珠海',
  Zhongshan: '中山',
  Huizhou: '惠州',
  Jiangmen: '江门',
  Zhanjiang: '湛江',
  Maoming: '茂名',
  Shantou: '汕头',
  Chaozhou: '潮州',
  Jieyang: '揭阳',
  Meizhou: '梅州',
  Heyuan: '河源',
  Yangjiang: '阳江',
  Qingyuan: '清远',
  Shaoguan: '韶关',
  Yunfu: '云浮',
  Zhaoqing: '肇庆',
  Shanwei: '汕尾',

  // === 福建 ===
  Fuzhou: '福州',
  Xiamen: '厦门',
  Quanzhou: '泉州',
  Zhangzhou: '漳州',
  Putian: '莆田',
  Sanming: '三明',
  Longyan: '龙岩',
  Ningde: '宁德',
  Nanping: '南平',

  // === 山东 ===
  Jinan: '济南',
  Qingdao: '青岛',
  Yantai: '烟台',
  Weifang: '潍坊',
  Zibo: '淄博',
  Linyi: '临沂',
  Jining: '济宁',
  "Tai'an": '泰安',
  Taian: '泰安',
  Weihai: '威海',
  Dezhou: '德州',
  Liaocheng: '聊城',
  Binzhou: '滨州',
  Heze: '菏泽',
  Rizhao: '日照',
  Dongying: '东营',
  Zaozhuang: '枣庄',

  // === 中部 - 湖北 ===
  Wuhan: '武汉',
  Yichang: '宜昌',
  Xiangyang: '襄阳',
  Shiyan: '十堰',
  Jingmen: '荆门',
  Jingzhou: '荆州',
  Huangshi: '黄石',
  Xiaogan: '孝感',
  Huanggang: '黄冈',
  Suizhou: '随州',
  Enshi: '恩施',

  // === 中部 - 湖南 ===
  Changsha: '长沙',
  Hengyang: '衡阳',
  Zhuzhou: '株洲',
  Xiangtan: '湘潭',
  Yueyang: '岳阳',
  Changde: '常德',
  Zhangjiajie: '张家界',
  Yiyang: '益阳',
  Chenzhou: '郴州',
  Yongzhou: '永州',
  Huaihua: '怀化',
  Loudi: '娄底',

  // === 中部 - 河南 ===
  Zhengzhou: '郑州',
  Luoyang: '洛阳',
  Kaifeng: '开封',
  Anyang: '安阳',
  Xinxiang: '新乡',
  Jiaozuo: '焦作',
  Xuchang: '许昌',
  Nanyang: '南阳',
  Shangqiu: '商丘',
  Xinyang: '信阳',
  Pingdingshan: '平顶山',

  // === 中部 - 江西 ===
  Nanchang: '南昌',
  Ganzhou: '赣州',
  Jiujiang: '九江',
  Jingdezhen: '景德镇',
  Yichun: '宜春',

  // === 西南 - 四川 ===
  Chengdu: '成都',
  Mianyang: '绵阳',
  Deyang: '德阳',
  Nanchong: '南充',
  Yibin: '宜宾',
  Zigong: '自贡',
  Panzhihua: '攀枝花',
  Luzhou: '泸州',
  Leshan: '乐山',
  Meishan: '眉山',

  // === 西南 - 云南/贵州 ===
  Kunming: '昆明',
  Dali: '大理',
  Lijiang: '丽江',
  Xishuangbanna: '西双版纳',
  Baoshan: '保山',
  Qujing: '曲靖',
  Yuxi: '玉溪',
  "Pu'er": '普洱',
  Puer: '普洱',
  Guiyang: '贵阳',
  Anshun: '安顺',
  Zunyi: '遵义',

  // === 西南 - 广西 ===
  Nanning: '南宁',
  Guilin: '桂林',
  Liuzhou: '柳州',
  Wuzhou: '梧州',
  Beihai: '北海',
  Qinzhou: '钦州',
  Yulin: '玉林',
  Baise: '百色',

  // === 海南 ===
  Haikou: '海口',
  Sanya: '三亚',

  // === 东北 ===
  Shenyang: '沈阳',
  Dalian: '大连',
  Anshan: '鞍山',
  Fushun: '抚顺',
  Benxi: '本溪',
  Dandong: '丹东',
  Jinzhou: '锦州',
  Yingkou: '营口',
  Liaoyang: '辽阳',
  Panjin: '盘锦',
  Huludao: '葫芦岛',
  Changchun: '长春',
  Jilin: '吉林',
  Siping: '四平',
  Tonghua: '通化',
  Yanji: '延吉',
  Harbin: '哈尔滨',
  Daqing: '大庆',
  Qiqihar: '齐齐哈尔',
  Mudanjiang: '牡丹江',
  Jiamusi: '佳木斯',
  Suihua: '绥化',

  // === 华北 - 河北 ===
  Shijiazhuang: '石家庄',
  Tangshan: '唐山',
  Qinhuangdao: '秦皇岛',
  Baoding: '保定',
  Handan: '邯郸',
  Xingtai: '邢台',
  Zhangjiakou: '张家口',
  Chengde: '承德',
  Cangzhou: '沧州',
  Langfang: '廊坊',
  Hengshui: '衡水',

  // === 华北 - 山西/内蒙 ===
  Taiyuan: '太原',
  Datong: '大同',
  Linfen: '临汾',
  Yuncheng: '运城',
  Changzhi: '长治',
  Jincheng: '晋城',
  Hohhot: '呼和浩特',
  Baotou: '包头',
  Ordos: '鄂尔多斯',
  Chifeng: '赤峰',
  Tongliao: '通辽',

  // === 西北 ===
  "Xi'an": '西安',
  Xian: '西安',
  Baoji: '宝鸡',
  Xianyang: '咸阳',
  "Yan'an": '延安',
  Yanan: '延安',
  Lanzhou: '兰州',
  Tianshui: '天水',
  Yinchuan: '银川',
  Xining: '西宁',
  Urumqi: '乌鲁木齐',
  Karamay: '克拉玛依',
  Kashgar: '喀什',
  Kashi: '喀什',
  Aksu: '阿克苏',
  Hotan: '和田',
  Korla: '库尔勒',
  Lhasa: '拉萨',
  Shigatse: '日喀则',
}

// 不区分大小写 + 去标点的 lookup
function normalize(s: string): string {
  return s
    .toLowerCase()
    .replace(/['\s’-]/g, '')
}

const cityIndex: Record<string, string> = {}
for (const [k, v] of Object.entries(CN_CITIES)) {
  cityIndex[normalize(k)] = v
}

const provinceIndex: Record<string, string> = {}
for (const [k, v] of Object.entries(CN_PROVINCES)) {
  provinceIndex[normalize(k)] = v
}

// 在指定 locale + country 上下文下,把英文省/州名转成本地名
// 没找到映射时返回 null,调用方可决定如何回退
export function cnProvinceName(name: string): string | null {
  return provinceIndex[normalize(name)] || null
}

export function cnCityName(name: string): string | null {
  return cityIndex[normalize(name)] || null
}
