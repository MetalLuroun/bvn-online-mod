package {
    import net.play5d.game.bvn.win.GameInterfaceManager;
    // Loaded in a child application domain which inherits the original game.
    public final class OnlineMenu extends GameInterfaceManager {
        public var original:Object;
        public var open:Function;
        public var localRules:Object;
        override public function saveGame(data:Object):void{
            // Even when an unrelated setting is saved during a match, write
            // the player's own settings, never the temporary online values.
            if(localRules&&data&&data.config){
                var saved:Object={},config:Object={},key:String;
                for(key in data)saved[key]=data[key];
                for(key in data.config)config[key]=localRules.hasOwnProperty(key)?localRules[key]:data.config[key];
                saved.config=config;
                original.saveGame(saved);
            }else original.saveGame(data);
        }
        override public function getGameMenu():Array {
            var entries:Array=original.getGameMenu();
            entries.unshift({txt:"ONLINE PLAY",cn:"　网络对战　",func:open});
            return entries;
        }
    }
}
